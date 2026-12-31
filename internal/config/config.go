// Package config reads the backend's own settings file, config.yaml in the data folder.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"

	"gopkg.in/yaml.v3"
)

type Config struct {
	// Networks to run, e.g. [whatsapp, telegram]; empty means all of DefaultNetworks that can run.
	Networks []string `yaml:"networks"`
	Telegram Telegram `yaml:"telegram"`
	// Slack is ignored: it keeps a config.yaml from a build with Slack loading.
	Slack yaml.Node `yaml:"slack"`
}

type Telegram struct {
	// Your own app keys from https://my.telegram.org (API development tools); they win over the built-in ones.
	APIID   int    `yaml:"api_id"`
	APIHash string `yaml:"api_hash"`
}

// DefaultNetworks are the networks run when config.yaml doesn't list any.
var DefaultNetworks = []string{"whatsapp", "telegram"}

// EnabledNetworks is the networks to run: the ones listed, or the default ones; Telegram only once it has its app keys.
func (c *Config) EnabledNetworks() []string {
	return c.Runnable(c.wanted())
}

// Runnable leaves out networks that can't start yet: Telegram without its app keys.
func (c *Config) Runnable(networks []string) []string {
	var out []string
	for _, name := range networks {
		if name == "telegram" && !c.HasTelegramKeys() {
			continue
		}
		out = append(out, name)
	}
	return out
}

// The app keys a build may carry, so Telegram works with nothing to set up. They're never in the repository: the
// Makefile passes them with -ldflags -X from TELEGRAM_API_ID and TELEGRAM_API_HASH.
var builtinTelegramAPIID, builtinTelegramAPIHash string

// TelegramKeys is Telegram's app keys: yours when config.yaml has both, else the build's; zero when there are none.
func (c *Config) TelegramKeys() (int, string) {
	if c.Telegram.APIID != 0 && c.Telegram.APIHash != "" {
		return c.Telegram.APIID, c.Telegram.APIHash
	}
	id, err := strconv.Atoi(builtinTelegramAPIID)
	if err != nil || id <= 0 || len(builtinTelegramAPIHash) != 32 {
		return 0, ""
	}
	return id, builtinTelegramAPIHash
}

// HasTelegramKeys reports whether there are app keys (from my.telegram.org) to run Telegram with.
func (c *Config) HasTelegramKeys() bool {
	id, _ := c.TelegramKeys()
	return id != 0
}

func (c *Config) wanted() []string {
	if len(c.Networks) > 0 {
		return c.Networks
	}
	return DefaultNetworks
}

// WithNetwork is the networks to run (listed, or by default) plus name, for turning a network on.
func (c *Config) WithNetwork(name string) []string {
	wanted := slices.Clone(c.wanted())
	if !slices.Contains(wanted, name) {
		wanted = append(wanted, name)
	}
	return wanted
}

// WantsTelegram reports whether Telegram is one of the networks to run (listed, or by default).
func (c *Config) WantsTelegram() bool {
	return slices.Contains(c.wanted(), "telegram")
}

// defaults is what a setting is when config.yaml doesn't mention it.
func defaults() *Config {
	return &Config{}
}

// Load reads the settings file; a missing file just means "all defaults".
func Load(path string) (*Config, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return defaults(), nil
	} else if err != nil {
		return nil, err
	}
	// It holds secrets like the Telegram keys, so refuse to use it if other users on this machine can read it.
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s can be read by other users; run: chmod 600 %q", path, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// Decoding into the defaults only overwrites the settings the file mentions.
	cfg := defaults()
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true) // a typo like "api-id" is an error instead of being silently ignored
	if err = decoder.Decode(cfg); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}
	return cfg, nil
}
