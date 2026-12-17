// Package tui is tuimessenger's terminal client: the chat list, chats, Ctrl+k, Ctrl+p and everything on screen.
package tui

import (
	"os"
	"slices"
	"strings"

	"maunium.net/go/mautrix/id"

	"github.com/whyyor/tuimessenger/internal/tui/config"
)

// profileEntry is one line of the profile switcher.
type profileEntry struct {
	ID        string   // what goes in Preferences.Profile: "all", "work", "network:whatsapp"
	Title     string   // what the switcher shows
	Networks  []string // for the icons; empty for All
	IsNetwork bool     // generated from a logged-in network
}

// switcherProfiles is what the profile switcher lists: All, your profiles in file order, then one per logged-in
// network, sorted.
func switcherProfiles(cfg *config.Config) []profileEntry {
	list := []profileEntry{
		{ID: "all", Title: "All"},
	}

	for _, p := range cfg.Profiles {
		list = append(list, profileEntry{ID: p.Name, Title: p.Name, Networks: p.Networks})
	}

	for _, name := range loggedInNetworks() {
		list = append(list, profileEntry{ID: "network:" + name, Title: networkName(name), Networks: []string{name}, IsNetwork: true})
	}

	return list
}

// loggedInNetworks are the networks with a login, sorted; none until the backend has said which ones.
func loggedInNetworks() []string {
	m := loggedOutNetworks.Load()
	if m == nil {
		return nil
	}

	var names []string
	for name, loggedOut := range *m {
		if !loggedOut {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// mutedByProfile says whether the active profile mutes notifications from a chat (mute_others): only your own
// profiles can, and only for chats outside both their networks and their single chats. The chat's own mute is
// untouched: this only skips the desktop notification, the unread count stays.
func (view *MainView) mutedByProfile(roomID id.RoomID, bridge string) bool {
	profile := view.config.FindProfile(view.config.Preferences.Profile)
	if profile == nil {
		return false
	}
	if !profile.MuteOthers {
		return false
	}
	return !slices.Contains(profile.Networks, bridge) && !profile.HasChat(string(roomID))
}

// applyStartProfile starts in TUIMESSENGER_PROFILE when it's All, a known network profile or one of yours (a desktop
// launcher's "always start in Work"), over the last profile used. It returns a note when it names none of them; the
// last profile then stays, so a typo never hides chats.
func applyStartProfile(cfg *config.Config) string {
	name := os.Getenv("TUIMESSENGER_PROFILE")
	if name == "" {
		return ""
	}
	network, isNetwork := strings.CutPrefix(name, "network:")
	if name == "all" || (isNetwork && slices.Contains(config.KnownNetworks, network)) || cfg.FindProfile(name) != nil {
		cfg.Preferences.Profile = name
		return ""
	}
	return "TUIMESSENGER_PROFILE: no profile called " + name
}
