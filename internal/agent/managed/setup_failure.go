package managed

import "errors"

// setupFailure carries only a fixed stage, never an underlying driver/OS error.
type setupFailure string

func (s setupFailure) Error() string { return ErrState.Error() }
func (s setupFailure) Unwrap() error { return ErrState }

// SetupFailureStep returns a closed-vocabulary stage safe for operator output.
func SetupFailureStep(err error) string {
	var failure setupFailure
	if !errors.As(err, &failure) {
		return ""
	}
	switch failure {
	case "state_profile", "state_destination", "state_parents", "state_create",
		"state_key", "state_seal", "state_persist", "state_spool",
		"state_database", "state_verify", "state_parent_close":
		return string(failure)
	default:
		return ""
	}
}
