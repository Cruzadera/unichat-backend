package csapi_test

import (
	"io"
	"net/http"
	"testing"

	"github.com/tidwall/gjson"
)

// Clients learn the backend's version and what it can do before logging in.
func TestVersionsAnnouncesServerAndPins(t *testing.T) {
	e := setup(t)
	url := *e.cli.HomeserverURL
	url.Path = "/_matrix/client/versions"
	resp, err := http.Get(url.String())
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		`com\.tuimessenger\.server.name`:                "unichat-backend",
		`com\.tuimessenger\.server.version`:             "v9.9.9",
		`unstable_features.com\.tuimessenger\.pinned`:   "true",
		`unstable_features.com\.tuimessenger\.networks`: "true",
		`versions.#(=="v1.11")`:                         "v1.11",
	} {
		if got := gjson.GetBytes(body, path).String(); got != want {
			t.Errorf("%s = %q, want %q in %s", path, got, want, body)
		}
	}
}
