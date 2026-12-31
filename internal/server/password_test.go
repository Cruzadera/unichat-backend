package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

func openTest(t *testing.T, dir string) *Backend {
	t.Helper()
	b, err := Open(context.Background(), Options{Log: zerolog.Nop(), DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	return b
}

func logIn(b *Backend, password string) int {
	body, _ := json.Marshal(map[string]any{"type": "m.login.password",
		"identifier": map[string]string{"type": "m.id.user", "user": Owner.Localpart()}, "password": password})
	rec := httptest.NewRecorder()
	b.API.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/_matrix/client/v3/login", strings.NewReader(string(body))))
	return rec.Code
}

// On an empty folder the backend makes up its own password, so it starts without a terminal.
func TestEnsurePasswordGeneratesOne(t *testing.T) {
	ctx, dir := context.Background(), filepath.Join(t.TempDir(), "data")
	b := openTest(t, dir)
	if err := b.EnsurePassword(ctx); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, PasswordFile)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("file mode %v, want 0600", info.Mode().Perm())
	}
	data, _ := os.ReadFile(path)
	password := strings.TrimSpace(string(data))
	if len(password) < 32 {
		t.Errorf("password of %d characters, want at least 32", len(password))
	}
	if code := logIn(b, password); code != http.StatusOK {
		t.Errorf("logging in with the file's password: %d", code)
	}
	// The next start keeps it.
	if err = b.EnsurePassword(ctx); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(path); string(again) != string(data) {
		t.Error("the password changed on the second start")
	}
}

// A password someone chose stays, and isn't written anywhere in the clear.
func TestEnsurePasswordKeepsChosenOne(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	b := openTest(t, dir)
	if err := b.API.SetPassword(ctx, "chosen by me"); err != nil {
		t.Fatal(err)
	}
	if err := b.EnsurePassword(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, PasswordFile)); !os.IsNotExist(err) {
		t.Errorf("no password file expected: %v", err)
	}
	if code := logIn(b, "chosen by me"); code != http.StatusOK {
		t.Errorf("the chosen password: %d", code)
	}
}

// A leftover password file others could read is replaced by a private one, not reused.
func TestEnsurePasswordReplacesLeftoverFile(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	path := filepath.Join(dir, PasswordFile)
	if err := os.WriteFile(path, []byte("leftover\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b := openTest(t, dir)
	if err := b.EnsurePassword(ctx); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("want a 0600 file: %v %v", info, err)
	}
	data, _ := os.ReadFile(path)
	if code := logIn(b, strings.TrimSpace(string(data))); code != http.StatusOK {
		t.Errorf("new password: %d", code)
	}
	if code := logIn(b, "leftover"); code != http.StatusForbidden {
		t.Errorf("leftover password: %d", code)
	}
}

// A password that can't be saved isn't set, so the next start makes one up again.
func TestEnsurePasswordNotSetWhenNotSaved(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, PasswordFile, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	b := openTest(t, dir)
	if err := b.EnsurePassword(ctx); err == nil {
		t.Fatal("want an error")
	}
	if has, err := b.API.HasPassword(ctx); err != nil || has {
		t.Errorf("has password = %v, %v", has, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".secret-*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}
