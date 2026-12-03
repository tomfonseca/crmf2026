package httpapi

import "testing"

func TestDeviceEnrollmentJSONRejectsAmbiguousOrSecretInput(t *testing.T) {
	good := `{"name":"Servidor","store_version":1,"send_email":false,"copy_network":false}`
	if !enrollmentObject([]byte(good)) {
		t.Fatal("valid input denied")
	}
	if !enrollmentObject([]byte(good[:len(good)-1] + `,"source_store":17}`)) {
		t.Fatal("explicit binding denied")
	}
	for _, raw := range []string{
		good[:len(good)-1] + `,"source_store":null}`,
		good[:len(good)-1] + `,"source_store":17,"source_store":18}`,
		`{"name":"A","name":"B","store_version":1,"send_email":false,"copy_network":false}`,
		`{"name":"A","store_version":1,"send_email":false,"copy_network":false,"email":"arbitrary@example.invalid"}`,
		`{"name":"A","store_version":1,"send_email":null,"copy_network":false}`,
		`{"name":"A","store_version":1,"copy_network":false}`,
		good + ` {}`, `[]`,
	} {
		if enrollmentObject([]byte(raw)) {
			t.Fatal("ambiguous input accepted")
		}
	}
}
