package main

import (
	"strings"
	"testing"
)

// A removed command (tui, agent, config…) must not start the backend as if nothing had been asked.
func TestNoArguments(t *testing.T) {
	if err := checkArgs(nil); err != nil {
		t.Errorf("no arguments: %v", err)
	}
	if err := checkArgs([]string{"tui", "-data", "x"}); err == nil || !strings.Contains(err.Error(), `unknown command "tui"`) {
		t.Errorf("a removed command: %v", err)
	}
}
