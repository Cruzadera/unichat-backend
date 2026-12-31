package config

import (
	"strings"
	"testing"
)

const testHash = "0123456789abcdef0123456789abcdef"

func setBuiltin(t *testing.T, id, hash string) {
	t.Helper()
	oldID, oldHash := builtinTelegramAPIID, builtinTelegramAPIHash
	t.Cleanup(func() { builtinTelegramAPIID, builtinTelegramAPIHash = oldID, oldHash })
	builtinTelegramAPIID, builtinTelegramAPIHash = id, hash
}

// A build with keys runs Telegram with no keys in config.yaml.
func TestBuiltinTelegramKeys(t *testing.T) {
	setBuiltin(t, "111", testHash)
	cfg := &Config{}
	if id, hash := cfg.TelegramKeys(); id != 111 || hash != testHash {
		t.Errorf("keys = %d %q", id, hash)
	}
	if !cfg.HasTelegramKeys() || len(cfg.Runnable([]string{"telegram"})) != 1 {
		t.Error("built-in keys don't count in the key check")
	}
}

// The user's keys win; half a pair is never mixed with the built-in one.
func TestUserTelegramKeysWin(t *testing.T) {
	setBuiltin(t, "111", testHash)
	own := strings.Repeat("u", 32)
	if id, hash := (&Config{Telegram: Telegram{APIID: 222, APIHash: own}}).TelegramKeys(); id != 222 || hash != own {
		t.Errorf("keys = %d %q, want the user's", id, hash)
	}
	for _, half := range []Telegram{{APIID: 222}, {APIHash: own}} {
		if id, hash := (&Config{Telegram: half}).TelegramKeys(); id != 111 || hash != testHash {
			t.Errorf("%+v: keys = %d %q, want the built-in pair", half, id, hash)
		}
	}
}

func TestNoTelegramKeys(t *testing.T) {
	for _, built := range [][2]string{{"", ""}, {"111", ""}, {"", testHash}, {"abc", testHash}, {"-1", testHash}, {"111", "short"}} {
		setBuiltin(t, built[0], built[1])
		cfg := &Config{}
		if id, hash := cfg.TelegramKeys(); id != 0 || hash != "" || cfg.HasTelegramKeys() {
			t.Errorf("%q: keys = %d %q", built, id, hash)
		}
	}
}
