// Package config is the TUI's settings: preferences, colours, keys and profiles, from terminal.yaml and
// tuimessenger.yaml.
package config

import (
	"slices"
	"strings"
)

// Profile is a named set of networks and single chats: while it's active, only their chats are listed.
type Profile struct {
	Name       string
	Networks   []string
	Chats      []string // room IDs of chats it shows whatever their network, e.g. a few work chats on WhatsApp
	MuteOthers bool     // while this profile is active, no notifications from chats outside it
}

// HasChat says whether the profile lists the chat with this room ID on its own.
func (p *Profile) HasChat(roomID string) bool {
	return slices.Contains(p.Chats, roomID)
}

// KnownNetworks are the network names a profile may list; add new networks here too (tui can't be imported here).
var KnownNetworks = []string{"whatsapp", "telegram", "slack", "instagram", "facebook", "signal"}

// FindProfile is the profile named name, or nil if the file doesn't define one.
func (config *Config) FindProfile(name string) *Profile {
	for i := range config.Profiles {
		if config.Profiles[i].Name == name {
			return &config.Profiles[i]
		}
	}
	return nil
}

// ProfileNetworks is the networks the active profile shows; all is true when it shows every chat (no profile, "all",
// or one that isn't defined, so nothing hides by mistake).
func (config *Config) ProfileNetworks() (networkList []string, all bool) {
	profile := config.Preferences.Profile
	if profile == "" || profile == "all" {
		return nil, true
	}

	if network, ok := strings.CutPrefix(profile, "network:"); ok {
		return []string{network}, false
	}

	if p := config.FindProfile(profile); p != nil {
		return p.Networks, false
	}

	return nil, true
}

// ProfileChats is the single chats the active profile shows on top of its networks (none for all or network profiles).
func (config *Config) ProfileChats() []string {
	if p := config.FindProfile(config.Preferences.Profile); p != nil {
		return p.Chats
	}
	return nil
}
