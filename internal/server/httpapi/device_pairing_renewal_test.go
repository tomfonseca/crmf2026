package httpapi

import "testing"

// Written regression only; running suites remains separately authorized.
func TestPairingRenewalClosedObject(t *testing.T) {
	good := `{"previous_pairing_id":"00000000-0000-7000-8000-000000000001","store_version":1}`
	if !pairingRenewalObject([]byte(good)) {
		t.Fatal("canonical shape denied")
	}
	for _, raw := range []string{`null`, `[]`, `{}`, `{"store_version":1}`, `{"previous_pairing_id":null,"store_version":1}`, `{"previous_pairing_id":"x","store_version":1,"store_version":2}`, `{"previous_pairing_id":"x","store_version":1,"code":"secret"}`, good + ` {}`, good + ` trailing`} {
		if pairingRenewalObject([]byte(raw)) {
			t.Fatal("noncanonical shape accepted")
		}
	}
}
