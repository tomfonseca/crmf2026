//go:build windows

package inventory

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"github.com/crmf/crmf/internal/shared/machineinfo"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var kernel = windows.NewLazySystemDLL("kernel32.dll")

func registryText(path, name string) *string {
	k, e := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if e != nil {
		return nil
	}
	defer func() { _ = k.Close() }()
	v, _, e := k.GetStringValue(name)
	v = strings.TrimSpace(v)
	if e != nil || v == "" || len(v) > 100 || strings.ContainsAny(v, "\x00\r\n") {
		return nil
	}
	return &v
}
func Collect() machineinfo.Report {
	r := machineinfo.Report{Schema: 1}
	var system [64]byte
	kernel.NewProc("GetNativeSystemInfo").Call(uintptr(unsafe.Pointer(&system[0])))
	arch := ""
	switch binary.LittleEndian.Uint16(system[:2]) {
	case 0:
		arch = "386"
	case 9:
		arch = "amd64"
	}
	if v := windows.RtlGetVersion(); v != nil && arch != "" {
		name := "Windows"
		if p := registryText(`SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "ProductName"); p != nil {
			name = *p
			if v.BuildNumber >= 22000 {
				name = strings.Replace(name, "Windows 10", "Windows 11", 1)
			}
		}
		r.OS = &machineinfo.OperatingSystem{Name: name, Version: fmt.Sprintf("%d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber), Architecture: arch}
	}
	logical := runtime.NumCPU()
	if n, _, _ := kernel.NewProc("GetActiveProcessorCount").Call(0xffff); n > 0 && n <= 4096 {
		logical = int(n)
	}
	r.Processor = &machineinfo.Processor{Model: registryText(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString"), LogicalProcessors: logical}
	proc := kernel.NewProc("GetLogicalProcessorInformationEx")
	var length uint32
	proc.Call(0, 0, uintptr(unsafe.Pointer(&length)))
	if length >= 8 && length <= 1<<20 {
		data := make([]byte, length)
		ok, _, _ := proc.Call(0, uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&length)))
		if ok != 0 && int(length) <= len(data) {
			count, off := 0, 0
			for off+8 <= int(length) {
				rel := binary.LittleEndian.Uint32(data[off:])
				size := int(binary.LittleEndian.Uint32(data[off+4:]))
				if size < 8 || off+size > int(length) {
					count = 0
					break
				}
				if rel == 0 {
					count++
				}
				off += size
			}
			if count > 0 && count <= logical && off == int(length) {
				r.Processor.PhysicalCores = &count
			}
		}
	}
	// Installed RAM, not the smaller OS-usable physical-memory counter.
	var installedKB uint64
	if ok, _, _ := kernel.NewProc("GetPhysicallyInstalledSystemMemory").Call(uintptr(unsafe.Pointer(&installedKB))); ok != 0 && installedKB > 0 && installedKB <= uint64(machineinfo.MaxInteger)/1024 {
		n := int64(installedKB * 1024)
		r.MemoryBytes = &n
	}
	drives, _, _ := kernel.NewProc("GetLogicalDrives").Call()
	if drives != 0 {
		r.Volumes = make([]machineinfo.Volume, 0)
		for i := 0; i < 26; i++ {
			if drives&(1<<i) == 0 {
				continue
			}
			unit := fmt.Sprintf("%c:", 'A'+i)
			path, _ := windows.UTF16PtrFromString(unit + `\`)
			kind, _, _ := kernel.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(path)))
			if kind != 3 && kind != 2 {
				continue
			}
			var available, total, free uint64
			err := windows.GetDiskFreeSpaceEx(path, &available, &total, &free)
			if err == windows.ERROR_NOT_READY && kind == 2 {
				continue
			} // Empty removable slot is not a mounted disk.
			if err != nil || total == 0 || total > uint64(machineinfo.MaxInteger) || free > total {
				r.Volumes = nil
				break
			}
			r.Volumes = append(r.Volumes, machineinfo.Volume{Unit: unit, Total: int64(total), Used: int64(total - free), Free: int64(free)})
		}
	}
	if !r.Valid() {
		return machineinfo.Report{Schema: 1}
	}
	return r
}
