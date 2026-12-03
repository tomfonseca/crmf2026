package managed

import (
	"errors"
	"testing"
)

func TestSetupFailureHasClosedNonsecretVocabulary(t *testing.T) {
	for _, step := range []setupFailure{"state_profile", "state_destination", "state_parents", "state_create", "state_key", "state_seal", "state_persist", "state_spool", "state_database", "state_verify", "state_parent_close"} {
		if !errors.Is(step, ErrState) || step.Error() != ErrState.Error() || SetupFailureStep(step) != string(step) {
			t.Fatal("unsafe setup failure contract")
		}
	}
	if SetupFailureStep(setupFailure("untrusted-value-never-emit")) != "" || SetupFailureStep(ErrState) != "" || SetupFailureStep(nil) != "" {
		t.Fatal("untrusted failure text exposed")
	}
}
