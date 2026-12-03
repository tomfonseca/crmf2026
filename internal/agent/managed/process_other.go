//go:build !windows

package managed

// Update health admission is Windows-native; no time/PID-only fallback.
func ProcessStamp(_ uint32) (string, error) { return "", ErrState }
