package tui

import (
	"testing"

	"github.com/whyyor/tuimessenger/internal/tui/config"
)

// TUIMESSENGER_PROFILE picks the profile to start in, over the last one used, when it's All, a network profile or
// one of yours; anything else is ignored (with a note) so a typo never hides chats.
func TestStartProfileFromEnv(t *testing.T) {
	cfg := &config.Config{Profiles: []config.Profile{{Name: "Trabajo", Chats: []string{"!a:x"}}}}
	for _, tc := range []struct {
		env, last, want string
		note            bool
	}{
		{"", "all", "all", false},
		{"Trabajo", "all", "Trabajo", false},
		{"all", "Trabajo", "all", false},
		{"network:whatsapp", "Trabajo", "network:whatsapp", false},
		{"Trabjo", "all", "all", true},
	} {
		t.Setenv("TUIMESSENGER_PROFILE", tc.env)
		cfg.Preferences.Profile = tc.last
		note := applyStartProfile(cfg)
		if cfg.Preferences.Profile != tc.want || (note != "") != tc.note {
			t.Errorf("env %q, last %q: profile %q note %q; want %q (note %v)", tc.env, tc.last, cfg.Preferences.Profile, note, tc.want, tc.note)
		}
	}
}
