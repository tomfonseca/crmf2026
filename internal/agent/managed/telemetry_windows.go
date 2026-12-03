//go:build windows

package managed

import (
	"fmt"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"golang.org/x/sys/windows"
)

func platformTelemetry(root string) agentcontrol.Telemetry {
	var t agentcontrol.Telemetry
	if v := windows.RtlGetVersion(); v != nil && v.MajorVersion > 0 && v.BuildNumber > 0 {
		s := fmt.Sprintf("%d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
		if (agentcontrol.Telemetry{WindowsVersion: &s}).Valid() {
			t.WindowsVersion = &s
		}
	}
	if privatefs.Check(root) != nil {
		return t
	}
	path, e := windows.UTF16PtrFromString(root)
	if e != nil {
		return t
	}
	var available, total, free uint64
	if windows.GetDiskFreeSpaceEx(path, &available, &total, &free) != nil || total > 9007199254740991 || free > total || available > free {
		return t
	}
	t.Disk = &agentcontrol.DiskUsage{Total: int64(total), Free: int64(free), Available: int64(available)}
	return t
}
