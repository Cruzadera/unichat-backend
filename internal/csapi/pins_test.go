package csapi_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/tidwall/gjson"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"github.com/whyyor/tuimessenger/internal/store"
)

func (f *fakeBridges) RefreshPins(roomID id.RoomID) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.pinRefreshes = append(f.pinRefreshes, roomID)
}

func TestOpeningHistoryRefreshesPins(t *testing.T) {
	e := setup(t)
	if _, err := e.cli.Messages(context.Background(), e.roomID, "", "", mautrix.DirectionBackward, nil, 10); err != nil {
		t.Fatal(err)
	}
	e.bridges.lock.Lock()
	defer e.bridges.lock.Unlock()
	if !slices.Equal(e.bridges.pinRefreshes, []id.RoomID{e.roomID}) {
		t.Errorf("refreshed = %v", e.bridges.pinRefreshes)
	}
}

func TestPinsReachSync(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	pin := func(body string) {
		content := store.PinnedContentOf([]store.Pin{{EventID: "$x", SenderName: "Alice", Body: body, Timestamp: 5}})
		_, err := e.conn.BotIntent().SendState(ctx, e.roomID, event.StatePinnedEvents, "", &event.Content{Parsed: content}, time.Time{})
		if err != nil {
			t.Fatal(err)
		}
	}
	bodyIn := func(resp *mautrix.RespSync) string {
		t.Helper()
		room := resp.Rooms.Join[e.roomID]
		if room == nil {
			t.Fatal("room missing from sync")
		}
		for _, evt := range append(room.State.Events, room.Timeline.Events...) {
			if evt.Type.Type == event.StatePinnedEvents.Type {
				raw := evt.Content.VeryRaw
				if gjson.GetBytes(raw, "pinned.0").Str != "$x" {
					t.Errorf("content = %s", raw)
				}
				return gjson.GetBytes(raw, `com\.tuimessenger\.pinned.0.body`).Str
			}
		}
		return ""
	}
	pin("first")
	full, err := e.cli.FullSyncRequest(ctx, mautrix.ReqSync{})
	if err != nil {
		t.Fatal(err)
	}
	if got := bodyIn(full); got != "first" {
		t.Errorf("initial sync pin = %q", got)
	}
	pin("second")
	next, err := e.cli.FullSyncRequest(ctx, mautrix.ReqSync{Since: full.NextBatch})
	if err != nil {
		t.Fatal(err)
	}
	if got := bodyIn(next); got != "second" {
		t.Errorf("incremental sync pin = %q", got)
	}
}
