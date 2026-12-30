package app

import (
	"context"
	"encoding/json"
	"reflect"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"maunium.net/go/mautrix/bridgev2"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"github.com/whyyor/tuimessenger/internal/bridges"
	"github.com/whyyor/tuimessenger/internal/csapi"
	"github.com/whyyor/tuimessenger/internal/store"
)

const (
	// A chat that stays open asks again and again; the network is asked at most this often.
	pinRefreshEvery   = time.Minute
	pinRefreshTimeout = 30 * time.Second
)

var _ csapi.PinRefresher = (*App)(nil)

// refreshPinsNow refreshes without waiting out the time since the last one.
func (a *App) refreshPinsNow(roomID id.RoomID) {
	a.pinLock.Lock()
	delete(a.pinRefreshed, roomID)
	a.pinLock.Unlock()
	a.RefreshPins(roomID)
}

// RefreshPins updates a chat's pinned messages in the background.
func (a *App) RefreshPins(roomID id.RoomID) {
	a.pinLock.Lock()
	defer a.pinLock.Unlock()
	if last, ok := a.pinRefreshed[roomID]; ok && time.Since(last) < pinRefreshEvery {
		return
	}
	if a.pinRefreshed == nil {
		a.pinRefreshed = make(map[id.RoomID]time.Time)
	}
	a.pinRefreshed[roomID] = time.Now()
	go func() {
		br, portal, err := a.portalFor(context.Background(), roomID)
		if err != nil {
			a.opts.Log.Debug().Err(err).Stringer("room_id", roomID).Msg("No pins for a room that isn't a chat")
			return
		}
		if err = a.refreshPins(br.BackgroundCtx, br, portal); err != nil {
			zerolog.Ctx(br.BackgroundCtx).Warn().Err(err).Stringer("room_id", roomID).Msg("Failed to refresh pinned messages")
		}
	}()
}

// refreshPins asks for a chat's pins and saves them if they changed. On any error the old ones stay.
func (a *App) refreshPins(ctx context.Context, br *bridgev2.Bridge, portal *bridgev2.Portal) error {
	lock, _ := a.pinWrites.LoadOrStore(portal.MXID, &sync.Mutex{})
	lock.(*sync.Mutex).Lock()
	defer lock.(*sync.Mutex).Unlock()
	// Counted from here, so waiting for an earlier refresh doesn't eat into it.
	ctx, cancel := context.WithTimeout(ctx, pinRefreshTimeout)
	defer cancel()

	var pins []store.Pin
	var err error
	switch br.ID {
	case "telegram":
		var owner *bridgev2.User
		if owner, err = br.GetUserByMXID(ctx, a.opts.Owner); err == nil {
			pins, err = bridges.TelegramPins(ctx, br, portal, owner)
		}
	case "whatsapp":
		pins, err = a.Store.NoticePins(ctx, portal.MXID, time.Now())
	default:
		return nil
	}
	if err != nil {
		return err
	}
	zerolog.Ctx(ctx).Info().Str("network", string(br.ID)).Int("pins", len(pins)).Msg("Refreshed pinned messages")
	content := store.PinnedContentOf(pins)
	current, err := a.Store.GetState(ctx, portal.MXID, event.StatePinnedEvents, "")
	if err != nil {
		return err
	}
	if current == nil && len(content.Pinned) == 0 {
		return nil
	} else if current != nil {
		var old store.PinnedContent
		if json.Unmarshal(current.Content.VeryRaw, &old) == nil && reflect.DeepEqual(old, content) {
			return nil
		}
	}
	// No time: it's state, not a line in the chat.
	_, err = br.Bot.SendState(ctx, portal.MXID, event.StatePinnedEvents, "", &event.Content{Parsed: content}, time.Time{})
	return err
}
