//go:build windows

package setupstage

import (
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// PROC_THREAD_ATTRIBUTE_JOB_LIST, Windows10+. Atomically binds the new process
// BEFORE its first thread can execute. Never create suspended/assign/resume or
// launch an uncontained fallback after an attribute/parent-job rejection.
const attributeJobList = uintptr(0x0002000d)

type jobAccounting struct {
	TotalUserTime, TotalKernelTime, PeriodUserTime, PeriodKernelTime  int64
	TotalPageFaults, TotalProcesses, ActiveProcesses, TotalTerminated uint32
}

func jobActive(handle windows.Handle) (uint32, error) {
	if handle == 0 {
		return 0, ErrActive
	}
	var info jobAccounting
	var length uint32
	var pin runtime.Pinner
	pin.Pin(&info)
	defer pin.Unpin()
	err := windows.QueryInformationJobObject(handle, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), &length)
	runtime.KeepAlive(&info)
	if err != nil || length != uint32(unsafe.Sizeof(info)) || info.TotalTerminated != 0 || info.ActiveProcesses > info.TotalProcesses {
		return 0, ErrActive
	}
	return info.ActiveProcesses, nil
}
func checkJobPolicy(handle windows.Handle) error {
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	var length uint32
	var pin runtime.Pinner
	pin.Pin(&info)
	defer pin.Unpin()
	err := windows.QueryInformationJobObject(handle, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), &length)
	runtime.KeepAlive(&info)
	// In particular no KILL_ON_JOB_CLOSE, BREAKAWAY or SILENT_BREAKAWAY.
	if err != nil || length != uint32(unsafe.Sizeof(info)) || info.BasicLimitInformation.LimitFlags != 0 {
		return ErrActive
	}
	return nil
}
func waitJobEmpty(handle windows.Handle) error {
	for {
		if checkJobPolicy(handle) != nil {
			return ErrActive
		}
		active, err := jobActive(handle)
		if err != nil {
			return ErrActive
		}
		if active == 0 {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Retain the actual native job, not just the worker PID or a durable bool.
func (p *nativeChild) treeQuiescent() error {
	if p.closed || !p.rootExited || p.job == 0 || checkJobPolicy(p.job) != nil {
		return ErrActive
	}
	active, err := jobActive(p.job)
	if err != nil || active != 0 {
		return ErrActive
	}
	return nil
}
