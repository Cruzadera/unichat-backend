package store

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

const pinRoom = id.RoomID("!pins:test")

var pinNow = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

type pinStore struct {
	t *testing.T
	s *Store
}

func newPinStore(t *testing.T) pinStore {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "store.db"), zerolog.Nop())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return pinStore{t, s}
}

func (p pinStore) add(eventID id.EventID, sender id.UserID, age time.Duration, content map[string]any, redacts id.EventID) {
	p.t.Helper()
	evtType := event.EventMessage
	if redacts != "" {
		evtType = event.EventRedaction
	}
	err := p.s.Write(context.Background(), func(ctx context.Context, w *Writer) error {
		_, err := w.AddEvent(ctx, &event.Event{ID: eventID, RoomID: pinRoom, Sender: sender, Type: evtType,
			Redacts: redacts, Timestamp: pinNow.Add(-age).UnixMilli(), Content: event.Content{Raw: content}})
		return err
	})
	if err != nil {
		p.t.Fatal(err)
	}
}

func (p pinStore) message(eventID id.EventID, age time.Duration, body string) {
	p.add(eventID, "@whatsapp_1:test", age, map[string]any{"msgtype": "m.text", "body": body}, "")
}

func (p pinStore) notice(eventID id.EventID, age time.Duration, body string, target id.EventID) {
	p.add(eventID, "@whatsapp_2:test", age, map[string]any{"msgtype": "m.notice", "body": body,
		"m.relates_to": map[string]any{"m.in_reply_to": map[string]any{"event_id": target}}}, "")
}

func (p pinStore) pinned() []id.EventID {
	p.t.Helper()
	pins, err := p.s.NoticePins(context.Background(), pinRoom, pinNow)
	if err != nil {
		p.t.Fatal(err)
	}
	return PinnedContentOf(pins).Pinned
}

func TestNoticePins(t *testing.T) {
	const day = 24 * time.Hour
	for name, tc := range map[string]struct {
		build func(p pinStore)
		want  []id.EventID
	}{
		"pins are listed oldest message first": {func(p pinStore) {
			p.notice("$n1", 2*time.Hour, "Pinned a message", "$b")
			p.notice("$n2", time.Hour, "Pinned a message", "$a")
		}, []id.EventID{"$a", "$b"}},
		"unpin": {func(p pinStore) {
			p.notice("$n1", 2*time.Hour, "Pinned a message", "$a")
			p.notice("$n2", time.Hour, "Unpinned a message", "$a")
		}, []id.EventID{}},
		"repin, replayed by timestamp not arrival": {func(p pinStore) {
			p.notice("$n3", time.Hour, "Pinned a message", "$a")
			p.notice("$n2", 2*time.Hour, "Unpinned a message", "$a")
			p.notice("$n1", 3*time.Hour, "Pinned a message", "$a")
		}, []id.EventID{"$a"}},
		"expiry after 30 days": {func(p pinStore) {
			p.notice("$n1", 31*day, "Pinned a message", "$a")
			p.notice("$n2", 29*day, "Pinned a message", "$b")
		}, []id.EventID{"$b"}},
		"redacted notice": {func(p pinStore) {
			p.notice("$n1", 2*time.Hour, "Pinned a message", "$a")
			p.notice("$n2", time.Hour, "Unpinned a message", "$a")
			p.add("$r", "@whatsapp_2:test", 0, map[string]any{}, "$n2")
		}, []id.EventID{"$a"}},
		"redacted and missing targets": {func(p pinStore) {
			p.notice("$n1", time.Hour, "Pinned a message", "$a")
			p.notice("$n2", time.Hour, "Pinned a message", "$gone")
			p.add("$r", "@whatsapp_1:test", 0, map[string]any{}, "$a")
		}, []id.EventID{}},
		"a text saying the same is not a notice": {func(p pinStore) {
			p.add("$n1", "@whatsapp_2:test", 0, map[string]any{"msgtype": "m.text", "body": "Pinned a message",
				"m.relates_to": map[string]any{"m.in_reply_to": map[string]any{"event_id": "$a"}}}, "")
		}, []id.EventID{}},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPinStore(t)
			p.message("$a", 60*day, "first")
			p.message("$b", 50*day, "second")
			tc.build(p)
			if got := p.pinned(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("pinned = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestNoticePinDetails(t *testing.T) {
	p := newPinStore(t)
	err := p.s.Write(context.Background(), func(ctx context.Context, w *Writer) error {
		_, err := w.SetProfile(ctx, "@whatsapp_1:test", Profile{Displayname: "Alice"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	p.message("$a", 2*time.Hour, "old text")
	p.add("$edit", "@whatsapp_1:test", time.Hour, map[string]any{"msgtype": "m.text", "body": "* new text",
		"m.new_content": map[string]any{"msgtype": "m.text", "body": "new text"},
		"m.relates_to":  map[string]any{"rel_type": "m.replace", "event_id": "$a"}}, "")
	p.notice("$n1", time.Minute, "Pinned a message", "$a")
	pins, err := p.s.NoticePins(context.Background(), pinRoom, pinNow)
	if err != nil {
		t.Fatal(err)
	}
	want := []Pin{{EventID: "$a", SenderName: "Alice", Body: "new text", Timestamp: pinNow.Add(-2 * time.Hour).UnixMilli()}}
	if !reflect.DeepEqual(pins, want) {
		t.Errorf("pins = %+v, want %+v", pins, want)
	}
}
