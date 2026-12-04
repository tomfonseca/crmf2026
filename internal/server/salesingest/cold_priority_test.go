package salesingest

import (
	"context"
	"testing"
)

func TestHotPreemptsColdAndColdWaitsForHot(t *testing.T) {
	ctx, finish, ok := startCold(t.Context())
	if !ok {
		t.Fatal("cold unexpectedly blocked")
	}
	hotDone := beginHot()
	select {
	case <-ctx.Done():
	case <-t.Context().Done():
		t.Fatal("cold was not preempted")
	}
	if _, _, ok := startCold(context.Background()); ok {
		t.Fatal("cold started during hot")
	}
	finish()
	hotDone()
	ctx, finish, ok = startCold(t.Context())
	if !ok || ctx.Err() != nil {
		t.Fatal("cold did not resume")
	}
	finish()
}
