//go:build windows

package setupelevation

import (
	"golang.org/x/sys/windows"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// SHELLEXECUTEINFOW with native-width union/handles. Source fixture asserts the
// SDK's112/60-byte ABI; no CLR, shell command line, PATH lookup or child secrets.
type shellInfo struct {
	Size, Mask                        uint32
	Window                            windows.Handle
	Verb, File, Parameters, Directory *uint16
	Show                              int32
	Instance                          windows.Handle
	IDList                            uintptr
	Class                             *uint16
	ClassKey                          windows.Handle
	HotKey                            uint32
	Icon, Process                     windows.Handle
}

func shellElevation(path, arg string) (windows.Handle, bool, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	initErr := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)
	if initErr != nil && initErr != syscall.Errno(1) {
		return 0, false, ErrElevation
	}
	defer windows.CoUninitialize()
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return 0, false, ErrElevation
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, false, ErrElevation
	}
	args, err := windows.UTF16PtrFromString(arg)
	if err != nil {
		return 0, false, ErrElevation
	}
	directory, _ := windows.UTF16PtrFromString(system)
	info := shellInfo{Mask: 0x40 | 0x100, Verb: verb, File: file, Parameters: args, Directory: directory, Show: 1}
	info.Size = uint32(unsafe.Sizeof(info))
	var pin runtime.Pinner
	pin.Pin(&info)
	pin.Pin(verb)
	pin.Pin(file)
	pin.Pin(args)
	pin.Pin(directory)
	defer pin.Unpin()
	proc := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")
	if proc.Find() != nil {
		return 0, false, ErrElevation
	}
	ok, _, _ := proc.Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(info)
	if ok == 0 {
		return info.Process, false, ErrElevation
	}
	if info.Process == 0 {
		return 0, true, ErrElevation
	}
	return info.Process, true, nil
}
func joinCurrent(n *nativeCustody) error {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return ErrElevation
	}
	n.job = h
	n.local = true
	if scopePolicy(h) != nil || windows.AssignProcessToJobObject(h, windows.CurrentProcess()) != nil {
		return ErrElevation
	}
	return nil
}
func scopePolicy(h windows.Handle) error {
	if h == 0 {
		return ErrElevation
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	var size uint32
	var pin runtime.Pinner
	pin.Pin(&info)
	defer pin.Unpin()
	err := windows.QueryInformationJobObject(h, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), &size)
	if err != nil || size != uint32(unsafe.Sizeof(info)) || info.BasicLimitInformation.LimitFlags != 0 {
		return ErrElevation
	}
	return nil
}

type scopeAccounting struct {
	User, Kernel, PeriodUser, PeriodKernel int64
	PageFaults, Total, Active, Terminated  uint32
}

func scopeActive(h windows.Handle) (uint32, error) {
	var a scopeAccounting
	var size uint32
	var pin runtime.Pinner
	pin.Pin(&a)
	defer pin.Unpin()
	err := windows.QueryInformationJobObject(h, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&a)), uint32(unsafe.Sizeof(a)), &size)
	if h == 0 || err != nil || size != uint32(unsafe.Sizeof(a)) || a.Terminated != 0 || a.Active > a.Total {
		return 0, ErrElevation
	}
	return a.Active, nil
}
func scopeContainsOnly(h windows.Handle, pid uint32) error {
	if pid == 0 || scopePolicy(h) != nil {
		return ErrElevation
	}
	var list struct {
		Assigned, Count uint32
		Processes       [8]uintptr
	}
	var size uint32
	var pin runtime.Pinner
	pin.Pin(&list)
	defer pin.Unpin()
	err := windows.QueryInformationJobObject(h, windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), &size)
	if err != nil || list.Assigned != 1 || list.Count != 1 || list.Processes[0] != uintptr(pid) {
		return ErrElevation
	}
	return nil
}
func waitScopeEmpty(h windows.Handle) error {
	for {
		if scopePolicy(h) != nil {
			return ErrElevation
		}
		active, err := scopeActive(h)
		if err != nil {
			return err
		}
		if active == 0 {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
}
