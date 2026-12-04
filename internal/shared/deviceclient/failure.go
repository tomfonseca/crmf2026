package deviceclient

import (
	"context"
	"errors"
	"strconv"
)

// httpFailure preserves sentinel matching without exposing headers, URLs or bodies.
type httpFailure struct {
	status int
	cause  error
}

func (e httpFailure) Error() string { return "http_" + strconv.Itoa(e.status) }
func (e httpFailure) Unwrap() error { return e.cause }

// FailureReason is a closed diagnostic vocabulary. Never return err.Error().
func FailureReason(err error) string {
	var h httpFailure
	if errors.As(err, &h) && h.status >= 100 && h.status <= 599 {
		return h.Error()
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, ErrOperationalIdentity):
		return "identity_mismatch"
	case errors.Is(err, ErrOperationalDenied):
		return "denied"
	case errors.Is(err, ErrOperationalLimited):
		return "limited"
	case errors.Is(err, ErrInlineRejected):
		return "invalid_response"
	case errors.Is(err, ErrUnavailable):
		return "unavailable"
	default:
		return "local_state"
	}
}
