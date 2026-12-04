package history

import (
	"context"
	"testing"
	"time"
)

func TestHotPreemptsColdReadButNeverWaitsForColdSend(t *testing.T) {
	var gate Gate
	cold, release, ok := gate.Cold(t.Context())
	if !ok {
		t.Fatal("cold rejected")
	}
	readDone := make(chan struct{})
	sending := make(chan struct{})
	go func() { <-cold.Done(); release(); close(readDone); <-sending }()
	started := time.Now()
	stop, e := gate.Hot(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	if time.Since(started) > 250*time.Millisecond {
		t.Fatal("hot waited for cold work")
	}
	select {
	case <-readDone:
	default:
		t.Fatal("simultaneous ERP reads")
	}
	if _, _, ok = gate.Cold(t.Context()); ok {
		t.Fatal("cold entered hot cycle")
	}
	stop()
	close(sending)
	_, release, ok = gate.Cold(t.Context())
	if !ok {
		t.Fatal("cold did not resume")
	}
	release()
}
func TestCancelledHotDoesNotStarveCold(t *testing.T) {
	var gate Gate
	stop, e := gate.Hot(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e = gate.Hot(ctx); e == nil {
		t.Fatal("cancelled hot admitted")
	}
	stop()
	_, release, ok := gate.Cold(t.Context())
	if !ok {
		t.Fatal("cancelled waiter retained priority")
	}
	release()
}
