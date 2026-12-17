package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/whyyor/tuimessenger/internal/tui/config"
	"maunium.net/go/mautrix/id"
)

// Pinned chats come first in the chat list (All and every profile that lists them), whatever their last message,
// with a pin icon; Alt+p pins the open chat and unpins it again, in memory and in tuimessenger.yaml (top-level
// pinned, comments kept). Pinning doesn't add a chat to a profile.
func TestPinnedChats(t *testing.T) {
	main, path := editorMain(t, "# mine\nprofiles:\n  work: {chats: ['!wa:x', '!fb:x']}\n  solo: {chats: ['!wa:x']}\n")
	uf, problems := config.ParseUserFile(mustRead(t, path), t.TempDir())
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	main.config.Profiles = uf.Profiles
	order := func() []string {
		var names []string
		for _, r := range main.roomList.visibleRooms("") {
			names = append(names, r.Name)
		}
		return names
	}
	main.config.Preferences.Profile = "all"
	before := order()
	if len(before) != 2 {
		t.Fatalf("all: %v", before)
	}
	older := before[1] // the older chat: pinning it must lift it
	olderID := id.RoomID("!wa:x")
	if older == "Nadia" {
		olderID = "!fb:x"
	}

	main.currentRoom = &RoomView{Room: main.matrix.GetRoom(olderID), parent: main}
	main.togglePin()
	if !slices.Equal(main.config.Pinned, []string{string(olderID)}) {
		t.Fatalf("pinned: %v", main.config.Pinned)
	}
	if got := string(mustRead(t, path)); !strings.Contains(got, "# mine") || !strings.Contains(got, "pinned: ['"+string(olderID)+"']") {
		t.Errorf("tuimessenger.yaml:\n%s", got)
	}
	for _, profile := range []string{"all", "work"} {
		main.config.Preferences.Profile = profile
		if got := order(); len(got) != 2 || got[0] != older {
			t.Errorf("%s: %v, want %s first", profile, got, older)
		}
	}
	if rows := drawList(main); !strings.Contains(rows[1], older) || !strings.Contains(rows[1], pinIcon) {
		t.Errorf("pin icon on the pinned row:\n%s", strings.Join(rows, "\n"))
	}
	if p := main.config.FindProfile("work"); !slices.Equal(p.Chats, []string{"!wa:x", "!fb:x"}) {
		t.Errorf("pinning doesn't change profiles: %+v", p)
	}
	if olderID == "!fb:x" {
		main.config.Preferences.Profile = "solo"
		if got := order(); slices.Contains(got, older) {
			t.Errorf("a pin doesn't list a chat outside the profile: %v", got)
		}
	}

	main.togglePin()
	main.config.Preferences.Profile = "all"
	if len(main.config.Pinned) != 0 || strings.Contains(string(mustRead(t, path)), "pinned") || !slices.Equal(order(), before) {
		t.Errorf("unpinned: %v %v\n%s", main.config.Pinned, order(), mustRead(t, path))
	}
}

// pinned is a top-level list of room IDs: duplicates dropped, anything else warned about.
func TestParsePinned(t *testing.T) {
	uf, problems := config.ParseUserFile([]byte("pinned: ['!a:x', '!a:x', nope]\n"), t.TempDir())
	if !slices.Equal(uf.Pinned, []string{"!a:x"}) || !uf.Set["pinned"] {
		t.Errorf("pinned: %v", uf.Pinned)
	}
	if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, `pinned: "nope" isn't a room ID`) }) {
		t.Errorf("problems: %v", problems)
	}
	if _, problems = config.ParseUserFile([]byte("pinned: x\n"), t.TempDir()); len(problems) != 1 {
		t.Errorf("not a list: %v", problems)
	}
}
