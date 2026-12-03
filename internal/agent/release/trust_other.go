//go:build !windows

package release

func Authenticode(_ string) error { return ErrRelease }
