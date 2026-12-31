package bridges

import (
	"slices"
	"testing"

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

func TestOnlyWhatsAppAndTelegram(t *testing.T) {
	if got, want := Available(), []string{"telegram", "whatsapp"}; !slices.Equal(got, want) {
		t.Errorf("Available() = %v, want %v", got, want)
	}
}
