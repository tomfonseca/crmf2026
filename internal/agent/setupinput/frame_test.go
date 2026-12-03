package setupinput

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func frame(purpose byte, secret []byte) []byte {
	result := append([]byte("CRMFSEC1"), purpose, 0, 0)
	binary.BigEndian.PutUint16(result[9:], uint16(len(secret)))
	return append(result, secret...)
}
func TestRead(t *testing.T) {
	for _, purpose := range []byte{Password, PairCode} {
		wire := frame(purpose, []byte("ABCD1234"))
		secret, err := Read(bytes.NewReader(wire), purpose)
		if err != nil || string(secret) != "ABCD1234" {
			t.Fatal("valid frame rejected")
		}
		clear(secret)
		for n := 0; n < len(wire); n++ {
			if s, e := Read(bytes.NewReader(wire[:n]), purpose); e != ErrInput || s != nil {
				t.Fatalf("truncation %d accepted", n)
			}
		}
		for _, altered := range [][]byte{append(bytes.Clone(wire), 0), append(bytes.Clone(wire), wire...), frame(3, []byte("ABCD1234")), frame(purpose, nil), frame(purpose, bytes.Repeat([]byte{'x'}, 1025)), frame(purpose, []byte("bad\nline")), frame(purpose, []byte("bad\rline")), frame(purpose, []byte("bad\x00line")), frame(purpose, []byte{255, 255, 255, 255, 255, 255, 255, 255})} {
			if s, e := Read(bytes.NewReader(altered), purpose); e != ErrInput || s != nil {
				t.Fatal("invalid frame accepted")
			}
		}
		wire[0] = 'X'
		if _, err = Read(bytes.NewReader(wire), purpose); err != ErrInput {
			t.Fatal("magic accepted")
		}
	}
	if _, err := Read(nil, Password); err != ErrInput {
		t.Fatal("nil reader")
	}
	for _, size := range []int{1, 1024} {
		s, e := Read(bytes.NewReader(frame(Password, bytes.Repeat([]byte{'a'}, size))), Password)
		if e != nil || len(s) != size {
			t.Fatal("password limit")
		}
		clear(s)
	}
	if _, e := Read(bytes.NewReader(frame(Password, []byte("ABCD1234"))), PairCode); e != ErrInput {
		t.Fatal("cross purpose accepted")
	}
	if _, e := Read(bytes.NewReader(frame(PairCode, []byte("short"))), PairCode); e != ErrInput {
		t.Fatal("code length accepted")
	}
}
func FuzzRead(f *testing.F) {
	f.Add(frame(Password, []byte("synthetic")), byte(1))
	f.Fuzz(func(t *testing.T, data []byte, purpose byte) {
		secret, err := Read(bytes.NewReader(data), purpose)
		defer clear(secret)
		if err != nil && (secret != nil || err != ErrInput) {
			t.Fatal("error retained input")
		}
		if err == nil && (len(secret) == 0 || len(secret) > Maximum) {
			t.Fatal("unbounded secret")
		}
	})
}
