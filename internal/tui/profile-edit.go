package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	backendconfig "github.com/whyyor/tuimessenger/internal/config"
	"github.com/whyyor/tuimessenger/internal/tui/config"
)

// profileFile is where profiles are written: tuimessenger.yaml, or the file it links to (a link into your
// dotfiles stays a link).
var profileFile = func() string {
	path := config.UserFilePath()
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

// profileNameProblem says what's wrong with a new name for the profile now called old ("" for a new one).
func profileNameProblem(cfg *config.Config, name, old string) string {
	switch {
	case name == "":
		return "Give it a name"
	case strings.EqualFold(name, "all"):
		return `"all" is built in; pick another name`
	case strings.ContainsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || r == ':' || r == '#' }):
		return "No spaces, : or # in the name"
	case name != old && cfg.FindProfile(name) != nil:
		return fmt.Sprintf("There's already a profile called %s", name)
	}
	return ""
}

// saveProfile writes a profile into tuimessenger.yaml (renaming it from old, "" for a new one) and updates the
// config to match; renaming the active profile keeps it active.
func (view *MainView) saveProfile(old string, profile config.Profile) error {
	name, path := profile.Name, profileFile()
	if old != "" && old != name {
		if err := backendconfig.RenameKey(path, []string{"profiles", old}, name); err != nil {
			return err
		}
	}
	// Lists left empty are removed, after the other is written, so the profile's section never empties on the way.
	lists := []struct {
		key    string
		values []string
	}{{"networks", profile.Networks}, {"chats", profile.Chats}}
	for _, list := range lists {
		if len(list.values) > 0 {
			if err := backendconfig.SetStringsAt(path, []string{"profiles", name, list.key}, list.values); err != nil {
				return err
			}
		}
	}
	for _, list := range lists {
		if len(list.values) == 0 {
			if err := backendconfig.DeleteKey(path, []string{"profiles", name, list.key}); err != nil {
				return err
			}
		}
	}
	// false is the default: written only when on, so the file stays as you'd write it by hand.
	muteKey := []string{"profiles", name, "mute_others"}
	var err error
	if profile.MuteOthers {
		err = backendconfig.SetBoolAt(path, muteKey, true)
	} else {
		err = backendconfig.DeleteKey(path, muteKey)
	}
	if err != nil {
		return err
	}
	cfg := view.config
	profile.Networks = slices.Clone(profile.Networks)
	profile.Chats = slices.Clone(profile.Chats)
	if i := slices.IndexFunc(cfg.Profiles, func(p config.Profile) bool { return old != "" && p.Name == old }); i >= 0 {
		cfg.Profiles[i] = profile // same place in the list, as in the file
	} else {
		cfg.Profiles = append(cfg.Profiles, profile)
	}
	if old != "" && old != name && cfg.Preferences.Profile == old {
		view.switchProfile(name, name)
	}
	return nil
}

// deleteProfile removes a profile from tuimessenger.yaml and the config; if it was active, All is shown.
func (view *MainView) deleteProfile(name string) error {
	if err := backendconfig.DeleteKey(profileFile(), []string{"profiles", name}); err != nil {
		return err
	}
	cfg := view.config
	cfg.Profiles = slices.DeleteFunc(cfg.Profiles, func(p config.Profile) bool { return p.Name == name })
	if cfg.Preferences.Profile == name {
		view.switchProfile("all", "All")
	}
	return nil
}

// toggleProfileChat adds the open chat to the active profile's single chats (profiles.<name>.chats), or takes it out.
// Chats are kept by room ID, so renaming a chat doesn't drop it. On All or a network profile it asks which of your
// profiles to add it to, or to make a new one with it.
func (view *MainView) toggleProfileChat() {
	if view.currentRoom == nil {
		toasts.Show(toastInfo, "Open a chat first")
		return
	}
	if profile := view.config.FindProfile(view.config.Preferences.Profile); profile != nil {
		view.toggleChatIn(profile.Name)
		return
	}
	view.ShowModal(newProfileChatPicker(view))
}

// openChat is the open chat's room ID and name.
func (view *MainView) openChat() (roomID, name string) {
	roomID, name = string(view.currentRoom.Room.ID), view.currentRoom.Room.ID.String()
	if n := view.currentRoom.Room.Meta.Current().Name; n != nil && *n != "" {
		name = *n
	}
	return roomID, name
}

// toggleChatIn adds the open chat to the named profile of yours, or takes it out; a profile's last chat stays.
func (view *MainView) toggleChatIn(profileName string) {
	profile := view.config.FindProfile(profileName)
	if profile == nil || view.currentRoom == nil {
		return
	}
	roomID, name := view.openChat()
	updated := *profile
	if profile.HasChat(roomID) {
		updated.Chats = slices.DeleteFunc(slices.Clone(profile.Chats), func(c string) bool { return c == roomID })
		if len(updated.Networks) == 0 && len(updated.Chats) == 0 {
			toasts.Show(toastInfo, "It's the last chat in "+profile.Name+": delete the profile instead")
			return
		}
	} else {
		updated.Chats = append(slices.Clone(profile.Chats), roomID)
	}
	if err := view.saveProfile(profile.Name, updated); err != nil {
		toasts.Show(toastError, "Couldn't save the profile: "+err.Error())
		return
	}
	if updated.HasChat(roomID) {
		toasts.Show(toastSuccess, "Added "+name+" to "+profile.Name)
	} else {
		toasts.Show(toastSuccess, "Removed "+name+" from "+profile.Name)
	}
}

// newProfileChatPicker asks which of your profiles the open chat goes in (or comes out of), or makes a new profile
// with it: Alt+o where no profile of yours is active.
func newProfileChatPicker(view *MainView) *CommandPalette {
	roomID, name := view.openChat()
	p := &CommandPalette{parent: view, grouped: true, title: " " + profileIcon + " " + name + " in a profile ",
		hint: "⏎ add or remove  esc cancel"}
	for _, profile := range view.config.Profiles {
		detail := "add"
		if profile.HasChat(roomID) {
			detail = "in it · remove"
		}
		p.items = append(p.items, &paletteItem{group: "Profiles", title: profile.Name, detail: detail,
			run: func() { view.toggleChatIn(profile.Name) }})
	}
	p.items = append(p.items, &paletteItem{group: "Profiles", title: "+ New profile with this chat",
		run: func() {
			e := NewProfileEditor(view, nil)
			e.chats = []string{roomID}
			view.ShowModal(e)
		}})
	p.refilter()
	return p
}
