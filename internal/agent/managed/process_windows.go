//go:build windows

package managed

import (
	"fmt"
	"golang.org/x/sys/windows"
)

// ProcessStamp prevents a stale startup row (including reused PID) from being
// accepted for a different Windows process lifetime.
func ProcessStamp(pid uint32) (string, error) {
	if pid == 0 {
		return "", ErrState
	}
	h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if e != nil {
		return "", ErrState
	}
	var created, exited, kernel, user windows.Filetime
	e = windows.GetProcessTimes(h, &created, &exited, &kernel, &user)
	ce := windows.CloseHandle(h)
	if e != nil || ce != nil {
		return "", ErrState
	}
	return fmt.Sprintf("%08x%08x", created.HighDateTime, created.LowDateTime), nil
}
