//go:build windows

package release

import (
	"golang.org/x/sys/windows"
	"os"
	"runtime"
	"unsafe"
)

var winVerifyTrust = windows.NewLazySystemDLL("wintrust.dll").NewProc("WinVerifyTrust")

type trustFile struct {
	Size    uint32
	Path    *uint16
	Handle  windows.Handle
	Subject *windows.GUID
}
type trustData struct {
	Size                  uint32
	Policy, SIP           uintptr
	UI, Revocation, Union uint32
	File                  *trustFile
	Action                uint32
	State                 windows.Handle
	URL                   *uint16
	Flags, UIContext      uint32
	SignatureSettings     uintptr
}

// Authenticode uses Windows chain/revocation policy with UI forbidden. It does
// not modify trust, import a certificate or use a caller-selected publisher.
// Native chain retrieval is not made interruptible by a Go context.
func Authenticode(path string) error {
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() {
		return ErrRelease
	}
	name, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return ErrRelease
	}
	h, e := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		return ErrRelease
	}
	defer windows.CloseHandle(h)
	f := trustFile{Path: name, Handle: h}
	f.Size = uint32(unsafe.Sizeof(f))
	data := trustData{UI: 2, Revocation: 1, Union: 1, File: &f, Action: 1, Flags: 0x80}
	data.Size = uint32(unsafe.Sizeof(data))
	action := windows.GUID{Data1: 0x00aac56b, Data2: 0xcd44, Data3: 0x11d0, Data4: [8]byte{0x8c, 0xc2, 0x00, 0xc0, 0x4f, 0xc2, 0x95, 0xee}}
	result, _, _ := winVerifyTrust.Call(0, uintptr(unsafe.Pointer(&action)), uintptr(unsafe.Pointer(&data)))
	data.Action = 2
	_, _, _ = winVerifyTrust.Call(0, uintptr(unsafe.Pointer(&action)), uintptr(unsafe.Pointer(&data)))
	runtime.KeepAlive(name)
	runtime.KeepAlive(f)
	if result != 0 {
		return ErrRelease
	}
	return nil
}
