package tui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/whyyor/tuimessenger/internal/tui/config"
	"maunium.net/go/mautrix/id"
)

func drawSidebar(t *testing.T, main *MainView, w, h int) (tcell.SimulationScreen, []string) {
	t.Helper()
	sim := tcell.NewSimulationScreen("")
	_ = sim.Init()
	sim.SetSize(w, h)
	main.roomList.Draw(sim)
	return sim, screenText(sim, w, h)
}

// With profiles of your own, the sidebar's first row is a bar of All and your profiles, the active one highlighted;
// a click on one switches to it. A profile's footer counts its chats and says when only they notify.
func TestSidebarProfileBar(t *testing.T) {
	resetLoggedOut(t)
	_, _, _ = fakeToasts(t)
	main := networksMain(t) // "Peter" on WhatsApp (!wa:x), "Nadia" on Messenger (!fb:x)
	main.config.Dir = t.TempDir()
	main.roomList.selectedTextColor, main.roomList.selectedBackgroundColor = ColorSelectionText, ColorSelectionBackground

	if _, lines := drawSidebar(t, main, 30, 6); strings.Contains(lines[0], "All") {
		t.Errorf("no profiles of yours: no bar\n%s", strings.Join(lines, "\n"))
	}

	main.config.Profiles = []config.Profile{{Name: "work", Chats: []string{"!wa:x"}, MuteOthers: true}}
	main.config.Preferences.Profile = "work"
	sim, lines := drawSidebar(t, main, 30, 6)
	text := strings.Join(lines, "\n")
	allX, workX := strings.Index(lines[0], "All"), strings.Index(lines[0], "work")
	if allX < 0 || workX < 0 {
		t.Fatalf("bar on the first row:\n%s", text)
	}
	if !strings.Contains(lines[1], "Peter") || strings.Contains(text, "Nadia") {
		t.Errorf("work lists only Peter, under the bar:\n%s", text)
	}
	if last := lines[5]; !strings.Contains(last, "1 chat") || !strings.Contains(last, "only these notify") {
		t.Errorf("footer: %q", last)
	}
	bg := func(x int) tcell.Color {
		_, _, st, _ := sim.GetContent(x, 0)
		_, b, _ := st.Decompose()
		return b
	}
	if bg(workX) == bg(allX) {
		t.Error("the active profile is highlighted")
	}

	// Click All: every chat, no footer.
	main.roomList.OnMouseEvent(click{tcell.NewEventMouse(allX, 0, tcell.Button1, 0)})
	if main.config.Preferences.Profile != "all" {
		t.Fatalf("clicked All: profile %q", main.config.Preferences.Profile)
	}
	_, lines = drawSidebar(t, main, 30, 6)
	text = strings.Join(lines, "\n")
	if !strings.Contains(text, "Peter") || !strings.Contains(text, "Nadia") || strings.Contains(text, "only these notify") {
		t.Errorf("all:\n%s", text)
	}
	// A row's click still opens the chat drawn there, below the bar.
	if roomID, ok := main.roomList.roomAt(1); !ok || !strings.Contains(lines[1], nameOf(main, roomID)) {
		t.Errorf("row 1 is %v %v, drawn %q", roomID, ok, lines[1])
	}
}

func nameOf(main *MainView, roomID id.RoomID) string {
	for _, r := range main.matrix.ReversedRoomList.Current() {
		if r.RoomID == roomID {
			return r.Name
		}
	}
	return "?"
}
