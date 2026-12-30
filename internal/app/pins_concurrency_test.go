package app

import (
	"context"
	"sync"
	"testing"

	"github.com/whyyor/tuimessenger/internal/matrixconn"
)

// Simultaneous refreshes of one chat must write each change exactly once and end on the newest state.
func TestPinsConcurrentRefreshWritesOnce(t *testing.T) {
	ctx := context.Background()
	c := newPinChat(t, "whatsapp")
	c.br.Matrix.(*matrixconn.Connector).OnNotice = nil // only the explicit refreshes below
	target := c.send(map[string]any{"msgtype": "m.text", "body": "hello"})
	for round := range 40 {
		body, want := "Pinned a message", 1
		if round%2 == 1 {
			body, want = "Unpinned a message", 0
		}
		c.notice(body, target)
		before := c.a.Store.LastPos()
		start := make(chan struct{})
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				<-start
				if err := c.a.refreshPins(ctx, c.br, c.portal); err != nil {
					t.Error(err)
				}
			})
		}
		close(start)
		wg.Wait()
		if writes := c.a.Store.LastPos() - before; writes != 1 {
			t.Fatalf("round %d: %d writes, want 1", round, writes)
		}
		if _, content := c.state(); len(content.Pinned) != want {
			t.Fatalf("round %d: pinned = %v, want %d", round, content.Pinned, want)
		}
	}
}
