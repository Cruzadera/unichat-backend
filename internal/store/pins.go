package store

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

// Pin is one pinned message, as listed in the room's pinned events state.
type Pin struct {
	EventID    id.EventID `json:"event_id"`
	SenderName string     `json:"sender_name"`
	Body       string     `json:"body"`
	Timestamp  int64      `json:"origin_server_ts"`
}

// PinnedContent is the content of m.room.pinned_events: the standard list, plus what a client needs to show
// each pin without having the message.
type PinnedContent struct {
	Pinned  []id.EventID `json:"pinned"`
	Details []Pin        `json:"com.tuimessenger.pinned"`
}

// PinnedContentOf builds the state content, oldest message first.
func PinnedContentOf(pins []Pin) PinnedContent {
	pins = slices.Clone(pins)
	slices.SortFunc(pins, func(a, b Pin) int {
		return cmp.Or(cmp.Compare(a.Timestamp, b.Timestamp), cmp.Compare(a.EventID, b.EventID))
	})
	// Never nil: after the last unpin the lists must be empty, not null.
	content := PinnedContent{Pinned: []id.EventID{}, Details: []Pin{}}
	for _, pin := range pins {
		content.Pinned = append(content.Pinned, pin.EventID)
		content.Details = append(content.Details, pin)
	}
	return content
}

// The WhatsApp bridge turns a pin or unpin into a notice replying to the message, with one of these bodies.
const (
	pinNotice   = "Pinned a message"
	unpinNotice = "Unpinned a message"
	// WhatsApp pins last 24 hours, 7 days or 30 days. The notice doesn't say which, so assume the longest.
	maxPinAge = 30 * 24 * time.Hour
)

// NoticePins rebuilds a room's pins from the stored pin and unpin notices.
func (s *Store) NoticePins(ctx context.Context, roomID id.RoomID, now time.Time) ([]Pin, error) {
	rows, err := s.db.Query(ctx, `
		SELECT `+eventColumns+` FROM local_events
		WHERE room_id = $1 AND type = 'm.room.message' AND state_key IS NULL
			AND json_extract(CAST(content AS TEXT), '$.msgtype') = 'm.notice'
			AND json_extract(CAST(content AS TEXT), '$.body') IN ($2, $3)
		ORDER BY timestamp, pos`, roomID, pinNotice, unpinNotice)
	if err != nil {
		return nil, err
	}
	notices, err := scanEvents(rows)
	if err != nil || len(notices) == 0 {
		return nil, err
	}
	redacted, err := s.redactedIn(ctx, roomID)
	if err != nil {
		return nil, err
	}
	pinnedAt := make(map[id.EventID]int64)
	for _, notice := range notices {
		var content event.MessageEventContent
		if err = json.Unmarshal(notice.Content.VeryRaw, &content); err != nil {
			return nil, fmt.Errorf("failed to read pin notice %s: %w", notice.ID, err)
		}
		target := content.RelatesTo.GetReplyTo()
		if target == "" || redacted[notice.ID] {
			continue
		}
		if content.Body == pinNotice {
			pinnedAt[target] = notice.Timestamp
		} else {
			delete(pinnedAt, target)
		}
	}
	var pins []Pin
	for target, at := range pinnedAt {
		if now.Sub(time.UnixMilli(at)) > maxPinAge || redacted[target] {
			continue
		}
		evt, err := s.GetEvent(ctx, target)
		if err != nil {
			return nil, err
		} else if evt == nil || evt.RoomID != roomID {
			continue
		}
		pin, err := s.pinOf(ctx, evt, redacted)
		if err != nil {
			return nil, err
		}
		pins = append(pins, pin)
	}
	return pins, nil
}

// redactedIn is the set of a room's deleted events.
func (s *Store) redactedIn(ctx context.Context, roomID id.RoomID) (map[id.EventID]bool, error) {
	rows, err := s.db.Query(ctx, `SELECT redacts FROM local_events WHERE room_id = $1 AND redacts IS NOT NULL`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	redacted := make(map[id.EventID]bool)
	for rows.Next() {
		var target id.EventID
		if err = rows.Scan(&target); err != nil {
			return nil, err
		}
		redacted[target] = true
	}
	return redacted, rows.Err()
}

// pinOf describes a stored message, with its newest text if it was edited.
func (s *Store) pinOf(ctx context.Context, evt *Event, redacted map[id.EventID]bool) (Pin, error) {
	pin := Pin{EventID: evt.ID, Timestamp: evt.Timestamp}
	profile, err := s.GetProfile(ctx, evt.Sender)
	if err != nil {
		return pin, err
	}
	pin.SenderName = cmp.Or(profile.Displayname, evt.Sender.Localpart())
	var content event.MessageEventContent
	if err = json.Unmarshal(evt.Content.VeryRaw, &content); err != nil {
		return pin, fmt.Errorf("failed to read pinned message %s: %w", evt.ID, err)
	}
	pin.Body = content.Body
	rows, err := s.db.Query(ctx, `
		SELECT `+eventColumns+` FROM local_events
		WHERE room_id = $1 AND type = 'm.room.message' AND sender = $2
			AND json_extract(CAST(content AS TEXT), '$."m.relates_to".rel_type') = 'm.replace'
			AND json_extract(CAST(content AS TEXT), '$."m.relates_to".event_id') = $3
		ORDER BY timestamp DESC, pos DESC`, evt.RoomID, evt.Sender, evt.ID)
	if err != nil {
		return pin, err
	}
	edits, err := scanEvents(rows)
	if err != nil {
		return pin, err
	}
	for _, edit := range edits {
		var changed event.MessageEventContent
		if !redacted[edit.ID] && json.Unmarshal(edit.Content.VeryRaw, &changed) == nil && changed.NewContent != nil {
			pin.Body = changed.NewContent.Body
			break
		}
	}
	return pin, nil
}
