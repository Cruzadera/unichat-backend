package service

import "testing"

// TuiMessenger's service is tuimessenger.service / com.whyyor.tuimessenger; this one must not replace it.
func TestOwnServiceName(t *testing.T) {
	if unitName != "unichat-backend.service" {
		t.Errorf("unit = %s", unitName)
	}
	if Label != "com.cruzadera.unichat-backend" {
		t.Errorf("label = %s", Label)
	}
}
