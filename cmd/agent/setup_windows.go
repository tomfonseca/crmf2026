//go:build windows

package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const setupServiceName = "CRMFAgent"

func setupRawCommandLine() string { return windows.UTF16PtrToString(windows.GetCommandLine()) }

func setupServiceRunning() (bool, error) {
	m, e := mgr.Connect()
	if e != nil {
		return false, e
	}
	defer m.Disconnect()
	s, e := m.OpenService(setupServiceName)
	if e != nil {
		return false, e
	}
	defer s.Close()
	q, e := s.Query()
	if e != nil {
		return false, e
	}
	return q.State == svc.Running, nil
}

// setupStartService starts CRMFAgent and waits until it reports Running. The
// agent only reports Running after its first heartbeat is acknowledged.
func setupStartService(ctx context.Context) error {
	m, e := mgr.Connect()
	if e != nil {
		return e
	}
	defer m.Disconnect()
	s, e := m.OpenService(setupServiceName)
	if e != nil {
		return e
	}
	defer s.Close()
	q, e := s.Query()
	if e != nil {
		return e
	}
	if q.State != svc.Running && q.State != svc.StartPending {
		if e = s.Start(); e != nil {
			return e
		}
	}
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		q, e = s.Query()
		if e != nil {
			return e
		}
		switch q.State {
		case svc.Running:
			return nil
		case svc.Stopped:
			return errors.New("service stopped")
		}
		time.Sleep(time.Second)
	}
	return errors.New("service start timeout")
}

// setupMarkConfigured lets the MSI skip the connection screen on upgrades.
func setupMarkConfigured(network, store string) error {
	k, _, e := registry.CreateKey(registry.LOCAL_MACHINE, `SOFTWARE\CRMF\Agente`, registry.SET_VALUE)
	if e != nil {
		return e
	}
	defer k.Close()
	if e = k.SetDWordValue("Configured", 1); e != nil {
		return e
	}
	if network != "" {
		_ = k.SetStringValue("Network", network)
		_ = k.SetStringValue("Store", store)
	}
	return nil
}

func setupElevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

// setupRelaunchElevated asks UAC to run this same command as administrator in
// a new console window.
func setupRelaunchElevated() error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	quoted := make([]string, 0, len(os.Args)-1)
	for _, a := range os.Args[1:] {
		quoted = append(quoted, windows.EscapeArg(a))
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	params, _ := windows.UTF16PtrFromString(strings.Join(quoted, " "))
	return windows.ShellExecute(0, verb, file, params, nil, windows.SW_SHOWNORMAL)
}

func setupShowMessage(title, text string, isError bool) {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	flags := uint32(windows.MB_OK | windows.MB_ICONINFORMATION | windows.MB_SETFOREGROUND | windows.MB_TOPMOST)
	if isError {
		flags = windows.MB_OK | windows.MB_ICONWARNING | windows.MB_SETFOREGROUND | windows.MB_TOPMOST
	}
	_, _ = windows.MessageBox(0, m, t, flags)
}
