package service

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestLaunchdPlist(t *testing.T) {
	plist := launchdPlist(Spec{Executable: "/Users/a b/.local/opt/unichat-backend/unichat-backend", DataDir: "/data & more", LogDir: "/logs"})
	// It must be valid XML, with paths escaped.
	if err := xml.Unmarshal([]byte(plist), new(struct{})); err != nil {
		t.Fatalf("not valid XML: %v\n%s", err, plist)
	}
	for _, want := range []string{
		"<string>" + Label + "</string>",
		"<string>/Users/a b/.local/opt/unichat-backend/unichat-backend</string>",
		"<string>-data</string>", "<string>/data &amp; more</string>",
		"<key>SuccessfulExit</key>\n\t\t<false/>", "<string>/logs/unichat-backend.log</string>",
	} {
		if !strings.Contains(plist, want) {
			t.Errorf("plist lacks %q:\n%s", want, plist)
		}
	}
	if strings.Contains(plist, "-network") {
		t.Error("networks come from config.yaml, not the command line")
	}
}

func TestSystemdUnit(t *testing.T) {
	unit := systemdUnit(Spec{Executable: "/home/pi/bin/unichat-backend", DataDir: `/home/pi/my "data" 100%`})
	for _, want := range []string{
		`ExecStart="/home/pi/bin/unichat-backend" -data "/home/pi/my \"data\" 100%%"`,
		"Restart=on-failure", "WantedBy=default.target",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("unit lacks %q:\n%s", want, unit)
		}
	}
}
