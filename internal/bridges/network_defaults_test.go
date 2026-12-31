package bridges

import (
	"slices"
	"testing"

	telegram "go.mau.fi/mautrix-telegram/pkg/connector"
	whatsapp "go.mau.fi/mautrix-whatsapp/pkg/connector"

	"github.com/whyyor/tuimessenger/internal/config"
)

func TestLinkedDeviceOS(t *testing.T) {
	for goos, want := range map[string]string{"darwin": "Mac OS", "linux": "Linux", "windows": "Windows", "freebsd": "Linux"} {
		if got := linkedDeviceOS(goos); got != want {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
}

func TestNetworkDefaults(t *testing.T) {
	wa, err := New("whatsapp", &config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	waCfg := wa.Connector.(*whatsapp.WhatsAppConnector).Config
	if waCfg.OSName == "tuimessenger" || waCfg.OSName == "" || waCfg.BrowserName != "chrome" {
		t.Errorf("WhatsApp linked device should look like a web session on this OS: %q / %q", waCfg.OSName, waCfg.BrowserName)
	}
}

// Telegram lists the device as UniChat, and gets the keys from the settings.
func TestTelegramDefaults(t *testing.T) {
	const hash = "0123456789abcdef0123456789abcdef"
	tg, err := New("telegram", &config.Config{Telegram: config.Telegram{APIID: 111, APIHash: hash}})
	if err != nil {
		t.Fatal(err)
	}
	tgCfg := tg.Connector.(*telegram.TelegramConnector).Config
	if tgCfg.DeviceInfo.DeviceModel != "UniChat" {
		t.Errorf("device = %q, want UniChat", tgCfg.DeviceInfo.DeviceModel)
	}
	if tgCfg.APIID != 111 || tgCfg.APIHash != hash {
		t.Errorf("keys = %d %q", tgCfg.APIID, tgCfg.APIHash)
	}
}

func TestOnlyWhatsAppAndTelegram(t *testing.T) {
	if got, want := Available(), []string{"telegram", "whatsapp"}; !slices.Equal(got, want) {
		t.Errorf("Available() = %v, want %v", got, want)
	}
}

// baseConfig is built by hand, so an option mautrix turns on by default stays off here unless it's set.
func TestMutesAreBridged(t *testing.T) {
	if !baseConfig("!x").BridgeMute {
		t.Error("mutes set on the phone must reach clients")
	}
}
