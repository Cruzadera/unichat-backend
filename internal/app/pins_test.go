package app

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/bridgev2"
	"maunium.net/go/mautrix/bridgev2/networkid"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"github.com/whyyor/tuimessenger/internal/config"
	"github.com/whyyor/tuimessenger/internal/matrixconn"
	"github.com/whyyor/tuimessenger/internal/store"
)

const pinOwner = id.UserID("@you:tuimessenger.local")

// pinChat is one chat of a network that was never connected: its database and our store, nothing else.
type pinChat struct {
	t      *testing.T
	a      *App
	br     *bridgev2.Bridge
	portal *bridgev2.Portal
}

func newPinChat(t *testing.T, network string) pinChat {
	t.Helper()
	ctx := context.Background()
	cfg := &config.Config{}
	cfg.Telegram.APIID, cfg.Telegram.APIHash = 1, "synthetic"
	a, err := New(ctx, Options{Log: zerolog.Nop(), Config: cfg, DataDir: t.TempDir(), Networks: []string{network},
		ServerName: "tuimessenger.local", Owner: pinOwner})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	br := a.Bridge(network)
	if err = br.DB.Upgrade(ctx); err != nil {
		t.Fatal(err)
	}
	br.BackgroundCtx = ctx // set by Start, which would connect
	portal, err := br.GetPortalByKey(ctx, networkid.PortalKey{ID: "channel:100", Receiver: "7"})
	if err != nil {
		t.Fatal(err)
	}
	portal.MXID, err = br.Bot.CreateRoom(ctx, &mautrix.ReqCreateRoom{BeeperLocalRoomID: "!pins:tuimessenger.local",
		BeeperInitialMembers: []id.UserID{pinOwner}})
	if err != nil {
		t.Fatal(err)
	}
	if err = portal.Save(ctx); err != nil {
		t.Fatal(err)
	}
	return pinChat{t, a, br, portal}
}

func (c pinChat) send(content map[string]any) id.EventID {
	c.t.Helper()
	resp, err := c.br.Bot.SendMessage(context.Background(), c.portal.MXID, event.EventMessage, &event.Content{Raw: content}, nil)
	if err != nil {
		c.t.Fatal(err)
	}
	return resp.EventID
}

func (c pinChat) notice(body string, target id.EventID) {
	c.send(map[string]any{"msgtype": "m.notice", "body": body,
		"m.relates_to": map[string]any{"m.in_reply_to": map[string]any{"event_id": target}}})
}

func (c pinChat) state() (*store.Event, store.PinnedContent) {
	c.t.Helper()
	evt, err := c.a.Store.GetState(context.Background(), c.portal.MXID, event.StatePinnedEvents, "")
	if err != nil {
		c.t.Fatal(err)
	}
	var content store.PinnedContent
	if evt != nil {
		if err = json.Unmarshal(evt.Content.VeryRaw, &content); err != nil {
			c.t.Fatal(err)
		}
	}
	return evt, content
}

func (c pinChat) refresh() {
	c.t.Helper()
	if err := c.a.refreshPins(context.Background(), c.br, c.portal); err != nil {
		c.t.Fatal(err)
	}
}

func (c pinChat) waitPinned() {
	c.t.Helper()
	for range 200 {
		if evt, _ := c.state(); evt != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.t.Fatal("the pinned state never arrived")
}

func TestPinsWrittenOnlyOnChange(t *testing.T) {
	c := newPinChat(t, "whatsapp")
	target := c.send(map[string]any{"msgtype": "m.text", "body": "hello"})
	c.refresh()
	if evt, _ := c.state(); evt != nil {
		t.Fatalf("a chat that never had pins got state: %s", evt.Content.VeryRaw)
	}

	c.notice("Pinned a message", target)
	c.refresh()
	first, content := c.state()
	if first == nil || len(content.Pinned) != 1 || content.Pinned[0] != target || len(content.Details) != 1 ||
		content.Details[0].EventID != target || content.Details[0].Body != "hello" {
		t.Fatalf("pinned state = %+v", content)
	}
	if !first.Hidden {
		t.Error("the state shouldn't be a line in the chat")
	}
	c.refresh()
	if again, _ := c.state(); again.ID != first.ID {
		t.Error("unchanged pins were written again")
	}

	c.notice("Unpinned a message", target)
	c.refresh()
	evt, _ := c.state()
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(evt.Content.VeryRaw, &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["pinned"]) != "[]" || string(raw["com.tuimessenger.pinned"]) != "[]" {
		t.Errorf("after the last unpin: %s", evt.Content.VeryRaw)
	}
}

// Telegram with no account logged in can't be asked, so whatever was there stays.
func TestPinsKeptOnError(t *testing.T) {
	ctx := context.Background()
	c := newPinChat(t, "telegram")
	old := store.PinnedContentOf([]store.Pin{{EventID: "$old", SenderName: "A", Body: "b", Timestamp: 1}})
	sent, err := c.br.Bot.SendState(ctx, c.portal.MXID, event.StatePinnedEvents, "", &event.Content{Parsed: old}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if err = c.a.refreshPins(ctx, c.br, c.portal); err == nil {
		t.Error("expected an error")
	}
	if evt, _ := c.state(); evt.ID != sent.EventID {
		t.Errorf("state replaced: %s", evt.Content.VeryRaw)
	}
}

func TestViewingRefreshesPinsThrottled(t *testing.T) {
	ctx := context.Background()
	c := newPinChat(t, "whatsapp")
	target := c.send(map[string]any{"msgtype": "m.text", "body": "hello"})
	c.notice("Pinned a message", target)
	c.a.SetViewing(ctx, c.portal.MXID)
	c.waitPinned()
	first, _ := c.state()

	// Only opening the chat again is under test, so the notice doesn't refresh by itself.
	c.br.Matrix.(*matrixconn.Connector).OnNotice = nil
	c.notice("Unpinned a message", target)
	c.a.RefreshPins(c.portal.MXID)
	time.Sleep(100 * time.Millisecond)
	if evt, _ := c.state(); evt.ID != first.ID {
		t.Error("the same room was refreshed again right away")
	}
}

// A chat already open asks for no more history: the notice itself has to refresh it, at once.
func TestPinNoticeRefreshesWithoutOpeningTheChat(t *testing.T) {
	c := newPinChat(t, "whatsapp")
	target := c.send(map[string]any{"msgtype": "m.text", "body": "hello"})
	c.a.RefreshPins(c.portal.MXID) // opened a moment before the pin: the next one on opening is a minute away
	time.Sleep(100 * time.Millisecond)
	c.notice("Pinned a message", target)
	c.waitPinned()
}
