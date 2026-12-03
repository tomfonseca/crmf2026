package main

import (
	"github.com/google/uuid"
	"testing"
)

func TestPrototypeBatch(t *testing.T) {
	id := uuid.NewString()
	for _, tc := range []struct {
		raw             string
		projected, want bool
	}{{"", false, true}, {id, true, true}, {id, false, false}, {"invalid", true, false}, {uuid.Nil.String(), true, false}} {
		_, err := prototypeBatch(tc.raw, tc.projected)
		if (err == nil) != tc.want {
			t.Fatalf("invalid configuration admission")
		}
	}
}
