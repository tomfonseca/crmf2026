//go:build !windows

package main

import (
	"context"
	"errors"
	"strings"
)

var errSetupWindowsOnly = errors.New("setup service operations require Windows")

func setupRawCommandLine() string { return "" }

func setupServiceRunning() (bool, error) { return false, errSetupWindowsOnly }

func setupStartService(context.Context) error { return errSetupWindowsOnly }

func setupMarkConfigured(string, string) error { return nil }

func setupElevated() bool { return true }

func setupRelaunchElevated() error { return errSetupWindowsOnly }

func setupShowMessage(title, text string, _ bool) { _ = strings.TrimSpace(title + text) }
