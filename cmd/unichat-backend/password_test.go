package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"github.com/whyyor/tuimessenger/internal/server"
)

func logInStatus(t *testing.T, dir, password string) int {
	t.Helper()
	b, err := server.Open(context.Background(), server.Options{Log: zerolog.Nop(), DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	body, _ := json.Marshal(map[string]any{"type": "m.login.password",
		"identifier": map[string]string{"type": "m.id.user", "user": ownerMXID.Localpart()}, "password": password})
	rec := httptest.NewRecorder()
	b.API.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/_matrix/client/v3/login", strings.NewReader(string(body))))
	return rec.Code
}

// A client sets its own password with no terminal: the first line piped in, spaces included.
func TestPasswordStdin(t *testing.T) {
	for _, input := range []string{"  my own password \n", "  my own password \r\n", "  my own password "} {
		ctx, dir := context.Background(), filepath.Join(t.TempDir(), "data")
		b, err := server.Open(ctx, server.Options{Log: zerolog.Nop(), DataDir: dir})
		if err != nil {
			t.Fatal(err)
		}
		err = b.EnsurePassword(ctx)
		b.Close()
		if err != nil {
			t.Fatal(err)
		}
		generated, err := os.ReadFile(filepath.Join(dir, server.PasswordFile))
		if err != nil {
			t.Fatal(err)
		}

		if err = passwordFrom(ctx, zerolog.Nop(), flags{dataDir: dir}, strings.NewReader(input)); err != nil {
			t.Fatalf("%q: %v", input, err)
		}
		if code := logInStatus(t, dir, "  my own password "); code != http.StatusOK {
			t.Errorf("%q: logging in with the piped password: %d", input, code)
		}
		if code := logInStatus(t, dir, strings.TrimSpace(string(generated))); code != http.StatusForbidden {
			t.Errorf("%q: the generated password still answers %d", input, code)
		}
		if _, err = os.Stat(filepath.Join(dir, server.PasswordFile)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%q: %s is stale but still there: %v", input, server.PasswordFile, err)
		}
	}
}

func TestPasswordStdinTooShort(t *testing.T) {
	for _, input := range []string{"", "\n", "1234567\nand a second line\n"} {
		dir := filepath.Join(t.TempDir(), "data")
		err := passwordFrom(context.Background(), zerolog.Nop(), flags{dataDir: dir}, strings.NewReader(input))
		if err == nil || !strings.Contains(err.Error(), "at least 8 characters") {
			t.Errorf("%q: %v", input, err)
		}
	}
}

// It sets the password and exits, so options that need the backend running are refused instead of ignored.
func TestPasswordStdinAlone(t *testing.T) {
	for _, f := range []flags{{setPassword: true}, {login: "whatsapp"}, {listen: "127.0.0.1:1"}, {allowRemote: true}} {
		f.dataDir = filepath.Join(t.TempDir(), "data")
		err := passwordFrom(context.Background(), zerolog.Nop(), f, strings.NewReader("long enough password\n"))
		if err == nil || !strings.Contains(err.Error(), "-password-stdin") {
			t.Errorf("%+v: %v", f, err)
		}
		if _, err = os.Stat(f.dataDir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%+v: touched the data folder", f)
		}
	}
}
