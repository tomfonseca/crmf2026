//go:build !windows

package setuppublisher

func nativeOpen(string) (candidate, error) { return nil, ErrPublisher }
