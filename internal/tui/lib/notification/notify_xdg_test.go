//go:build !windows && !darwin

package notification

import (
	"slices"
	"testing"
)

// Notifications name tuimessenger as their app, with its icon and desktop entry, so the desktop shows them as
// tuimessenger's (not the terminal's) and groups them under its settings; low urgency unless critical.
func TestNotifyArgs(t *testing.T) {
	got := notifyArgs("Peter", "hi", false)
	want := []string{"-a", "tuimessenger", "-i", "tuimessenger", "-h", "string:desktop-entry:tuimessenger", "-u", "low", "Peter", "hi"}
	if !slices.Equal(got, want) {
		t.Errorf("normal: %q\nwant %q", got, want)
	}
	if got := notifyArgs("Peter", "hi", true); slices.Contains(got, "low") {
		t.Errorf("critical isn't low: %q", got)
	}
}
