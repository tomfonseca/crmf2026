//go:build windows

package bootstrap

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"unsafe"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/installer/serviceproof"
	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/google/uuid"
	"golang.org/x/sys/windows"
)

type nativeServiceExecutor struct{}

func nativeServicePlan(ctx context.Context, p serviceproof.Plan) error {
	if !p.Valid() || ctx.Err() != nil {
		return ErrState
	}
	base, e := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if e != nil {
		return ErrState
	}
	base = filepath.Join(base, "CRMF")
	expected := filepath.Join(base, "updater.exe")
	if p.Service == serviceproof.Agent {
		version := filepath.Base(filepath.Dir(p.Executable))
		if version == "dev" || !installprotocol.ValidVersion(version) {
			return ErrState
		}
		expected = filepath.Join(base, "versions", version, "agent.exe")
	}
	if !samePath(p.Executable, expected) || privatefs.CheckCode(p.Executable) != nil {
		return ErrState
	}
	if p.Service == serviceproof.Updater {
		if privatefs.CheckSystem(p.StateRoot) != nil {
			return ErrState
		}
	} else if privatefs.Check(p.StateRoot) != nil {
		return ErrState
	}
	f, e := os.Open(p.Executable)
	if e != nil {
		return ErrState
	}
	hash := sha256.New()
	n, e := io.Copy(hash, io.LimitReader(f, (64<<20)+1))
	closeErr := f.Close()
	if e != nil || closeErr != nil || n < 1 || n > 64<<20 || hex.EncodeToString(hash.Sum(nil)) != p.ExecutableSHA256 || ctx.Err() != nil {
		return ErrState
	}
	return nil
}
func (nativeServiceExecutor) Register(ctx context.Context, p serviceproof.Plan) (err error) {
	if e := nativeServicePlan(ctx, p); e != nil {
		return e
	}
	manager, e := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT|windows.SC_MANAGER_CREATE_SERVICE)
	if e != nil {
		return ErrState
	}
	defer func() {
		if windows.CloseServiceHandle(manager) != nil {
			err = ErrUncertain
		}
	}()
	name, e := windows.UTF16PtrFromString(string(p.Service))
	if e != nil {
		return ErrState
	}
	existing, e := windows.OpenService(manager, name, windows.SERVICE_QUERY_CONFIG|windows.SERVICE_QUERY_STATUS)
	if e == nil {
		_ = windows.CloseServiceHandle(existing)
		return ErrUncertain
	}
	if !errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return ErrUncertain
	}
	command, e := p.CommandLine()
	if e != nil {
		return ErrState
	}
	binary, e := windows.UTF16PtrFromString(command)
	if e != nil {
		return ErrState
	}
	account, e := windows.UTF16PtrFromString(serviceAccount(p))
	if e != nil {
		return ErrState
	}
	if ctx.Err() != nil {
		return ErrUncertain
	}
	// Exactly one CreateService, demand-start/normal/own process. No replace,
	// DeleteService, recovery action, password or automatic start/rollback.
	service, e := windows.CreateService(manager, name, name, windows.SERVICE_CHANGE_CONFIG|windows.SERVICE_QUERY_CONFIG|windows.SERVICE_QUERY_STATUS, windows.SERVICE_WIN32_OWN_PROCESS, windows.SERVICE_DEMAND_START, windows.SERVICE_ERROR_NORMAL, binary, nil, nil, nil, account, nil)
	if e != nil {
		return ErrUncertain
	}
	defer func() {
		if windows.CloseServiceHandle(service) != nil {
			err = ErrUncertain
		}
	}()
	info := p.ServiceSIDType
	// Config2 is part of the same original fenced registration attempt. A failure
	// preserves the new stopped service and pending intent; never recreate/delete.
	if windows.ChangeServiceConfig2(service, windows.SERVICE_CONFIG_SERVICE_SID_INFO, (*byte)(unsafe.Pointer(&info))) != nil || ctx.Err() != nil {
		return ErrUncertain
	}
	return nil
}
func (nativeServiceExecutor) Start(ctx context.Context, p serviceproof.Plan) (err error) {
	if e := nativeServicePlan(ctx, p); e != nil {
		return e
	}
	nonce, e := uuid.NewRandom()
	if e != nil {
		return ErrState
	}
	before, e := serviceproof.Observe(ctx, nonce, p)
	if e != nil || before.Presence != "present" || !before.ConfigurationMatches || !before.BinaryMatches || before.State != uint32(windows.SERVICE_STOPPED) || before.PID != 0 {
		return ErrUncertain
	}
	manager, e := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if e != nil {
		return ErrUncertain
	}
	defer func() {
		if windows.CloseServiceHandle(manager) != nil {
			err = ErrUncertain
		}
	}()
	name, e := windows.UTF16PtrFromString(string(p.Service))
	if e != nil {
		return ErrState
	}
	service, e := windows.OpenService(manager, name, windows.SERVICE_START|windows.SERVICE_QUERY_CONFIG|windows.SERVICE_QUERY_STATUS)
	if e != nil {
		return ErrUncertain
	}
	defer func() {
		if windows.CloseServiceHandle(service) != nil {
			err = ErrUncertain
		}
	}()
	if ctx.Err() != nil {
		return ErrUncertain
	}
	// One start request. Its return is NOT readiness. Only independent observation
	// of this original effect may confirm progress; no Stop/restart/kill/retry.
	if windows.StartService(service, 0, nil) != nil {
		return ErrUncertain
	}
	return nil
}
