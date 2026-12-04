package privatefs

import (
	"errors"
	"fmt"
	"syscall"
)

// Failure exposes only a fixed operation label and numeric OS code, never paths
// or arbitrary native/driver error text. Unwrap preserves retry/stop sentinels.
type Failure struct {
	Step  string
	Code  uint32
	kind  error
	cause error
}

func (e *Failure) Error() string { return fmt.Sprintf("%s win32=%d", e.Step, e.Code) }
func (e *Failure) Unwrap() []error {
	if e.cause == nil {
		return []error{e.kind}
	}
	return []error{e.kind, e.cause}
}
func Diagnose(step string, kind, cause error) error {
	var code syscall.Errno
	errors.As(cause, &code)
	return &Failure{Step: step, Code: uint32(code), kind: kind, cause: cause}
}

// Detail deliberately does not fall back to err.Error().
func Detail(err error) string {
	var e *Failure
	if errors.As(err, &e) {
		result := e.Error()
		if nested := Detail(e.cause); nested != "" {
			result += " [" + nested + "]"
		}
		return result
	}
	return ""
}
