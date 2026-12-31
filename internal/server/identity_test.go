package server

import (
	"path/filepath"
	"runtime"
	"testing"
)

// The backend runs next to TuiMessenger (127.0.0.1:8008, a tuimessenger folder) without sharing either.
func TestOwnPortAndDataDir(t *testing.T) {
	if DefaultListen != "127.0.0.1:28008" {
		t.Errorf("DefaultListen = %s", DefaultListen)
	}
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("XDG_DATA_HOME", base)
	want := filepath.Join(base, "unichat-backend")
	if runtime.GOOS == "darwin" {
		want = filepath.Join(base, "Library", "Application Support", "unichat-backend")
	}
	if got := DefaultDataDir(); got != want {
		t.Errorf("DefaultDataDir() = %s, want %s", got, want)
	}
}
