package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A config.yaml from a build with Slack keeps loading: its section is ignored.
func TestSlackSectionIsIgnored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	orig := "networks: [whatsapp, slack]\nslack:\n  include_channels: false\n"
	if err := os.WriteFile(path, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"whatsapp", "slack"}; !slices.Equal(cfg.Networks, want) {
		t.Errorf("networks = %v, want %v", cfg.Networks, want)
	}
}

func TestSetBool(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	orig := "# backend settings.\ntelegram:\n  # Your own app keys.\n  api_id: 123\n  api_hash: abc\n\nslack:\n  # Bridge channels too.\n  include_channels: true\n"
	if err := os.WriteFile(path, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetBool(path, "slack", "include_channels", false); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	for _, want := range []string{"# backend settings.", "# Your own app keys.", "api_hash: abc", "# Bridge channels too.", "include_channels: false"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q in:\n%s", want, data)
		}
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("file mode %v, want 0600", info.Mode().Perm())
	}
	if cfg, err := Load(path); err != nil || cfg.Telegram.APIID != 123 {
		t.Errorf("read back: %+v %v", cfg, err)
	}

	// No file and no section yet, and an empty "slack:" line.
	for _, orig := range []string{"", "slack:\n"} {
		path = filepath.Join(t.TempDir(), "config.yaml")
		if orig != "" {
			_ = os.WriteFile(path, []byte(orig), 0o600)
		}
		if err := SetBool(path, "slack", "include_channels", true); err != nil {
			t.Fatal(err)
		}
		if data, _ = os.ReadFile(path); !strings.Contains(string(data), "include_channels: true") {
			t.Errorf("from %q:\n%s", orig, data)
		}
	}
}

func TestEnabledNetworks(t *testing.T) {
	cfg := defaults()
	if got := strings.Join(cfg.EnabledNetworks(), ","); got != "whatsapp" {
		t.Errorf("no Telegram keys: %s", got)
	}
	cfg.Telegram = Telegram{APIID: 1, APIHash: "x"}
	if got := strings.Join(cfg.EnabledNetworks(), ","); got != "whatsapp,telegram" {
		t.Errorf("with Telegram keys: %s", got)
	}
	cfg.Networks = []string{"telegram"}
	if got := strings.Join(cfg.EnabledNetworks(), ","); got != "telegram" {
		t.Errorf("listed: %s", got)
	}
}

func TestSetIntAndString(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	_ = os.WriteFile(path, []byte("# keep me\nslack:\n  include_channels: false\n"), 0o600)
	if err := SetInt(path, "telegram", "api_id", 12345); err != nil {
		t.Fatal(err)
	}
	if err := SetString(path, "telegram", "api_hash", "0123456789abcdef0123456789abcdef"); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.Telegram.APIID != 12345 || cfg.Telegram.APIHash != "0123456789abcdef0123456789abcdef" {
		t.Errorf("read back: %+v %v", cfg, err)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "# keep me") {
		t.Errorf("comments must stay:\n%s", data)
	}
	if got := strings.Join(cfg.EnabledNetworks(), ","); !strings.Contains(got, "telegram") {
		t.Errorf("with keys saved, Telegram runs on the next start: %s", got)
	}
}

func TestTelegramWithoutKeysNeverBlocks(t *testing.T) {
	cfg := defaults()
	cfg.Networks = []string{"whatsapp", "telegram"}
	if got := strings.Join(cfg.EnabledNetworks(), ","); got != "whatsapp" || !cfg.WantsTelegram() {
		t.Errorf("listed without keys: runs %q, wanted %v", got, cfg.WantsTelegram())
	}
	cfg.Networks = []string{"whatsapp"}
	if cfg.WantsTelegram() {
		t.Error("not listed: not wanted")
	}
	cfg.Networks = nil
	if !cfg.WantsTelegram() || strings.Contains(strings.Join(cfg.EnabledNetworks(), ","), "telegram") {
		t.Error("default set: wanted, but not run without keys")
	}
	if got := strings.Join(cfg.Runnable([]string{"telegram", "dummy"}), ","); got != "dummy" {
		t.Errorf("-network telegram,dummy without keys: %q", got)
	}
}

// Turning a network on writes the whole list at the top level, keeping the rest of the file.
func TestSetNetworksList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	orig := "# tuimessenger settings.\nslack:\n  include_channels: false\n"
	if err := os.WriteFile(path, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	wanted := cfg.WithNetwork("dummy")
	if want := append(slices.Clone(DefaultNetworks), "dummy"); !slices.Equal(wanted, want) {
		t.Errorf("WithNetwork = %v, want %v", wanted, want)
	}
	if err = SetStrings(path, "", "networks", wanted); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	for _, want := range []string{"# tuimessenger settings.", "include_channels: false", "networks: [whatsapp, telegram, dummy]"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q in:\n%s", want, data)
		}
	}
	if cfg, err = Load(path); err != nil || !slices.Equal(cfg.Networks, wanted) {
		t.Errorf("read back: %v %v", cfg.Networks, err)
	}
	if again := cfg.WithNetwork("telegram"); !slices.Equal(again, wanted) {
		t.Errorf("a listed network isn't added twice: %v", again)
	}
}
