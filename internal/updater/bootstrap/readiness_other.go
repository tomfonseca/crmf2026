//go:build !windows

package bootstrap

import "context"

func nativeAgentProcess(context.Context, uint32, string) (string, error) { return "", ErrUncertain }
