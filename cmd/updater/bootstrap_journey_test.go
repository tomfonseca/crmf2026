package main

import (
	"bytes"
	"context"
	"testing"
)

func TestJourneyClosedSelectorsAndUnconfiguredPublisherBeforeState(t *testing.T) {
	if !bootstrapAction("bootstrap-journey-step") {
		t.Fatal("journey dispatcher missing")
	}
	for _, args := range [][]string{nil, {"--package"}, {"--package", "x", "--force"}, {"--package", "x", "--package", "y"}, {"--package=x"}, {"--package", "x", "--password", "forbidden"}, {"--package", "x", "--state", "other"}, {"--package", "x", "--code", "forbidden"}, {"--package", "x", "--shell", "cmd"}} {
		var out bytes.Buffer
		if code := managedBootstrap(context.Background(), "bootstrap-journey-step", args, &out); code != 2 || out.Len() != 0 {
			t.Fatal("selector bypass")
		}
	}
	var out bytes.Buffer
	// Source pin is intentionally unconfigured: refuse BEFORE filesystem/pipe or
	// protected state. Do not silently turn this into an unsigned fixture mode.
	if code := managedBootstrap(context.Background(), "bootstrap-journey-step", []string{"--package", `Z:\not-opened\package.json`}, &out); code != 1 || out.Len() != 0 {
		t.Fatal("missing publisher admitted operational ingress")
	}
}
