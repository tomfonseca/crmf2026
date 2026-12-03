//go:build windows

package bootstrap

import (
	"context"
	"fmt"
	"golang.org/x/sys/windows"
	"path/filepath"
)

func nativeAgentProcess(ctx context.Context, pid uint32, executable string) (string, error) {
	sid, _, _, e := windows.LookupSID("", `NT SERVICE\CRMFAgent`)
	if e != nil || sid == nil {
		return "", ErrUncertain
	}
	return nativeProcessAccount(ctx, pid, executable, sid)
}

// Query-only handles, not PROCESS_VM_READ/WRITE, terminate, impersonation or
// token adjustment. Unexpected token/image strings are never returned/logged.
func nativeProcessAccount(ctx context.Context, pid uint32, executable string, expected *windows.SID) (stamp string, err error) {
	if ctx.Err() != nil || pid == 0 || expected == nil {
		return "", ErrUncertain
	}
	process, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if e != nil {
		return "", ErrUncertain
	}
	defer func() {
		if windows.CloseHandle(process) != nil {
			stamp = ""
			err = ErrUncertain
		}
	}()
	var token windows.Token
	if windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token) != nil {
		return "", ErrUncertain
	}
	defer func() {
		if token.Close() != nil {
			stamp = ""
			err = ErrUncertain
		}
	}()
	user, e := token.GetTokenUser()
	if e != nil || user == nil || !user.User.Sid.Equals(expected) {
		return "", ErrUncertain
	}
	var path [32768]uint16
	length := uint32(len(path))
	if windows.QueryFullProcessImageName(process, 0, &path[0], &length) != nil || length == 0 || length >= uint32(len(path)) || !samePath(filepath.Clean(windows.UTF16ToString(path[:length])), filepath.Clean(executable)) {
		return "", ErrUncertain
	}
	var exit uint32
	if windows.GetExitCodeProcess(process, &exit) != nil || exit != 259 || ctx.Err() != nil {
		return "", ErrUncertain
	}
	var created, exited, kernel, used windows.Filetime
	if windows.GetProcessTimes(process, &created, &exited, &kernel, &used) != nil || ctx.Err() != nil {
		return "", ErrUncertain
	}
	return fmt.Sprintf("%08x%08x", created.HighDateTime, created.LowDateTime), nil
}
