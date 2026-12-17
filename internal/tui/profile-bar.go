package tui

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
	"go.mau.fi/mauview"

	"github.com/whyyor/tuimessenger/internal/tui/widget"
)

// profilePill is one profile in the sidebar's profile bar, at cells x..x+w-1 of its row.
type profilePill struct {
	id, title string
	x, w      int
}

// profileBar lays out All and your own profiles as pills on one row of width cells, after the profile icon. It's
// empty when you have no profiles of your own (only All to pick) or they don't fit; the sidebar then falls back to
// naming the active profile.
func (list *RoomList) profileBar(width int) []profilePill {
	cfg := list.parent.config
	if len(cfg.Profiles) == 0 {
		return nil
	}
	pills := []profilePill{{id: "all", title: "All"}}
	for _, p := range cfg.Profiles {
		title := p.Name
		if p.MuteOthers {
			title += " " + mutedIcon // only its chats notify: say so, so missing notifications aren't a mystery
		}
		pills = append(pills, profilePill{id: p.Name, title: title})
	}
	// A network profile (Ctrl+o → WhatsApp) gets a pill while it's active, so the bar never shows the wrong one.
	if active := cfg.Preferences.Profile; strings.HasPrefix(active, "network:") && list.profileShown() {
		pills = append(pills, profilePill{id: active, title: activeProfileTitle(list.parent)})
	}
	x := 1 + runewidth.StringWidth(profileIcon) + 1
	for i := range pills {
		pills[i].x, pills[i].w = x, runewidth.StringWidth(pills[i].title)+2
		x += pills[i].w + 1
	}
	if x-1 > width {
		return nil
	}
	return pills
}

// activePill is the pill of the active profile: All for "all", a network profile or one that isn't defined.
func (list *RoomList) activePill(pills []profilePill) int {
	active := list.parent.config.Preferences.Profile
	for i, p := range pills {
		if p.id == active {
			return i
		}
	}
	return 0
}

// drawProfileBar draws the pills on row y, the active one in the selection colours.
func (list *RoomList) drawProfileBar(screen mauview.Screen, pills []profilePill, y, width int) {
	dim := tcell.StyleDefault.Foreground(ColorStatusText)
	widget.WriteLine(screen, mauview.AlignLeft, profileIcon, 1, y, width, dim)
	active := list.activePill(pills)
	for i, p := range pills {
		style := dim
		if i == active {
			style = tcell.StyleDefault.Foreground(list.selectedTextColor).Background(list.selectedBackgroundColor).Bold(true)
		}
		widget.WriteLine(screen, mauview.AlignLeft, " "+p.title+" ", p.x, y, p.w, style)
	}
}

// pillAt is the pill drawn at column x of the bar.
func pillAt(pills []profilePill, x int) (profilePill, bool) {
	for _, p := range pills {
		if x >= p.x && x < p.x+p.w {
			return p, true
		}
	}
	return profilePill{}, false
}

// profileFooter is the last row while one of your profiles is active: how many chats it lists and, with
// mute_others, that only they notify, so quiet chats elsewhere aren't a mystery.
func (list *RoomList) profileFooter(chats int) string {
	p := list.parent.config.FindProfile(list.parent.config.Preferences.Profile)
	if p == nil {
		return ""
	}
	text := fmt.Sprintf("%d chats", chats)
	if chats == 1 {
		text = "1 chat"
	}
	if p.MuteOthers {
		text += " · only these notify"
	}
	return text
}
