//go:build !windows

package serviceproof

import (
	"context"
	"errors"
	"testing"
)

func TestNonWindowsNativeAdapterCannotInventAbsenceOrReadiness(t *testing.T) {
	o, e := Observe(context.Background(), fixtureEffectID, samplePlan())
	if !errors.Is(e, ErrUnsupported) || o.Presence != "" || o.ConfigurationMatches || o.BinaryMatches {
		t.Fatal("unsupported OS invented native evidence")
	}
}
