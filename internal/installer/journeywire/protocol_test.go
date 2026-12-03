package journeywire

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func frame(public string, secret []byte) []byte {
	h := []byte("CRMFJNY1\x00\x00")
	binary.BigEndian.PutUint16(h[8:], uint16(len(public)))
	return append(append(h, []byte(public)...), secret...)
}
func TestFramedSecretAndEOF(t *testing.T) {
	input := frame(`{"protocol":"installer-journey/v1","operation":"Pair"}`, []byte("CRMFSEC1\x02\x00\x08ABCD2345"))
	r, s, e := Read(bytes.NewReader(input))
	defer clear(s)
	if e != nil || r.Operation != Pair || string(s) != "ABCD2345" {
		t.Fatal("real secret frame refused")
	}
	for _, bad := range [][]byte{input[:len(input)-1], append(bytes.Clone(input), 0), frame(`{"protocol":"installer-journey/v1","operation":"Pair","password":"hidden"}`, []byte("CRMFSEC1\x02\x00\x08ABCD2345")), frame(`{"protocol":"installer-journey/v1","operation":"Pair"}`, []byte("CRMFSEC1\x01\x00\x08ABCD2345")), frame(`{"protocol":"installer-journey/v1","operation":"Pair","operation":"Pair"}`, []byte("CRMFSEC1\x02\x00\x08ABCD2345")), frame(`{"protocol":"installer-journey/v1","operation":"Inspect","database":null}`, nil), frame(`{"protocol":"installer-journey/v1","Operation":"Inspect"}`, nil), frame(`{"protocol":"installer-journey/v1","operation":"Inspect"}`, []byte("extra"))} {
		_, secret, e := Read(bytes.NewReader(bad))
		clear(secret)
		if e == nil {
			t.Fatal("invalid framing accepted")
		}
	}
}
func TestClosedCatalogNoCommandsOrSecretFields(t *testing.T) {
	for _, op := range []Operation{"cmd", "powershell", "StartService", "reset", "force", "kill", "export-key", "RegisterService", "1"} {
		if op.Valid() {
			t.Fatal("open command catalog")
		}
	}
	good := `{"protocol":"installer-journey/v1","operation":"Inspect"}`
	if _, s, e := Read(bytes.NewReader(frame(good, nil))); e != nil || len(s) > 0 {
		t.Fatal(e)
	}
	if (Request{Protocol: Protocol, Operation: PrepareIdentities}).Valid() {
		t.Fatal("invented destination")
	}
}
