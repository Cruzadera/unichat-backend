package main

import (
	"path/filepath"
	"runtime"
	"testing"
)

// Logs don't mix with TuiMessenger's either.
func TestOwnLogDir(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("XDG_STATE_HOME", base)
	want := filepath.Join(base, "unichat-backend")
	if runtime.GOOS == "darwin" {
		want = filepath.Join(base, "Library", "Logs", "unichat-backend")
	}
	if got := defaultLogDir(); got != want {
		t.Errorf("defaultLogDir() = %s, want %s", got, want)
	}
}
