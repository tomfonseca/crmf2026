//go:build windows

package serviceproof

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

type nativeBackend struct{}
type nativeReader struct{ handle windows.Handle }

func (nativeBackend) Open(name Service) (reader, error) { return openQueryService(string(name)) }

// Only query rights, including for the manager. mgr.Connect defaults to ALL_ACCESS
// and is intentionally not used. No service-control capability is acquired.
func openQueryService(name string) (reader, error) {
	p, e := windows.UTF16PtrFromString(name)
	if e != nil {
		return nil, ErrUnconfirmed
	}
	m, e := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if e != nil {
		return nil, ErrUnconfirmed
	}
	h, e := windows.OpenService(m, p, windows.SERVICE_QUERY_CONFIG|windows.SERVICE_QUERY_STATUS)
	closeErr := windows.CloseServiceHandle(m)
	if closeErr != nil {
		if e == nil {
			_ = windows.CloseServiceHandle(h)
		}
		return nil, ErrUnconfirmed
	}
	if errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil, errAbsent
	}
	if e != nil {
		return nil, ErrUnconfirmed
	}
	return &nativeReader{h}, nil
}
func (r *nativeReader) Close() error { return windows.CloseServiceHandle(r.handle) }
func boundedText(b []byte, p *uint16) (string, error) {
	if p == nil {
		return "", nil
	}
	if len(b) < 2 {
		return "", ErrUnconfirmed
	}
	base := uintptr(unsafe.Pointer(&b[0]))
	address := uintptr(unsafe.Pointer(p))
	if address < base || address-base >= uintptr(len(b)-1) || (address-base)%2 != 0 {
		return "", ErrUnconfirmed
	}
	// #nosec G103 -- pointer returned inside a kernel-filled buffer; its bounds
	// and UTF-16 alignment were checked above before constructing this view.
	u := unsafe.Slice(p, (len(b)-int(address-base))/2)
	for i, v := range u {
		if v == 0 {
			r := utf16.Decode(u[:i])
			encoded := utf16.Encode(r)
			if len(encoded) != i {
				return "", ErrUnconfirmed
			}
			for j := range encoded {
				if encoded[j] != u[j] {
					return "", ErrUnconfirmed
				}
			}
			return string(r), nil
		}
	}
	return "", ErrUnconfirmed
}
func config2(h windows.Handle, kind uint32, min int) ([]byte, error) {
	b := make([]byte, 8192)
	var n uint32
	var pin runtime.Pinner
	pin.Pin(&b[0])
	pin.Pin(&n)
	defer pin.Unpin()
	if windows.QueryServiceConfig2(h, kind, &b[0], uint32(len(b)), &n) != nil || n < uint32(min) || n > uint32(len(b)) {
		return nil, ErrUnconfirmed
	}
	return b[:n], nil
}
func (r *nativeReader) Snapshot() (snapshot, error) {
	var s snapshot
	b := make([]byte, 8192)
	var n uint32
	// SCM writes absolute UTF-16 pointers into this byte buffer. A Go stack
	// allocation is not safe: later stack growth cannot relocate those pointers.
	// Pin explicitly so the buffer escapes and stays stable through decoding.
	var pin runtime.Pinner
	pin.Pin(&b[0])
	pin.Pin(&n)
	defer pin.Unpin()
	// #nosec G103 -- aligned Go allocation, Windows QUERY_SERVICE_CONFIG layout.
	p := (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&b[0]))
	if windows.QueryServiceConfig(r.handle, p, uint32(len(b)), &n) != nil || n < uint32(unsafe.Sizeof(*p)) || n > uint32(len(b)) {
		return s, ErrUnconfirmed
	}
	var e error
	if s.Command, e = boundedText(b[:n], p.BinaryPathName); e != nil {
		return snapshot{}, e
	}
	if s.Account, e = boundedText(b[:n], p.ServiceStartName); e != nil {
		return snapshot{}, e
	}
	dependencies, e := boundedText(b[:n], p.Dependencies)
	if e != nil {
		return snapshot{}, e
	}
	s.Dependencies = dependencies != ""
	s.Type = p.ServiceType
	s.Start = p.StartType
	s.ErrorControl = p.ErrorControl
	runtime.KeepAlive(b)
	b, e = config2(r.handle, windows.SERVICE_CONFIG_DELAYED_AUTO_START_INFO, 4)
	if e != nil {
		return snapshot{}, e
	}
	// #nosec G103 -- bounded four-byte native configuration value.
	s.Delayed = *(*uint32)(unsafe.Pointer(&b[0])) != 0
	b, e = config2(r.handle, windows.SERVICE_CONFIG_SERVICE_SID_INFO, 4)
	if e != nil {
		return snapshot{}, e
	}
	// #nosec G103 -- bounded four-byte native configuration value.
	s.SIDType = *(*uint32)(unsafe.Pointer(&b[0]))
	b, e = config2(r.handle, windows.SERVICE_CONFIG_FAILURE_ACTIONS, int(unsafe.Sizeof(windows.SERVICE_FAILURE_ACTIONS{})))
	if e != nil {
		return snapshot{}, e
	}
	// #nosec G103 -- kernel-filled, size-checked SERVICE_FAILURE_ACTIONS header.
	recovery := (*windows.SERVICE_FAILURE_ACTIONS)(unsafe.Pointer(&b[0]))
	s.RecoveryActions = recovery.ActionsCount != 0
	command, e := boundedText(b, recovery.Command)
	if e != nil {
		return snapshot{}, e
	}
	reboot, e := boundedText(b, recovery.RebootMsg)
	if e != nil {
		return snapshot{}, e
	}
	s.RecoveryActions = s.RecoveryActions || command != "" || reboot != ""
	runtime.KeepAlive(b)
	var state windows.SERVICE_STATUS_PROCESS
	pin.Pin(&state)
	if windows.QueryServiceStatusEx(r.handle, windows.SC_STATUS_PROCESS_INFO, (*byte)(unsafe.Pointer(&state)), uint32(unsafe.Sizeof(state)), &n) != nil {
		return snapshot{}, ErrUnconfirmed
	}
	s.RuntimeType = state.ServiceType
	s.State = state.CurrentState
	s.PID = state.ProcessId
	s.Win32Exit = state.Win32ExitCode
	s.ServiceExit = state.ServiceSpecificExitCode
	return s, nil
}
func finalMatches(h windows.Handle, path string, directory bool) bool {
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &info) != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || (info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != directory {
		return false
	}
	var name [32768]uint16
	n, e := windows.GetFinalPathNameByHandle(h, &name[0], uint32(len(name)), 0)
	return e == nil && n > 0 && n < uint32(len(name)) && strings.EqualFold(strings.TrimPrefix(windows.UTF16ToString(name[:n]), `\\?\`), path)
}
func (nativeBackend) HashBinary(ctx context.Context, path string) (result string, err error) {
	if !localPath(path) || ctx.Err() != nil {
		return "", ErrUnconfirmed
	}
	root, e := windows.UTF16PtrFromString(path[:3])
	if e != nil || windows.GetDriveType(root) != windows.DRIVE_FIXED {
		return "", ErrUnconfirmed
	}
	var fs [32]uint16
	if windows.GetVolumeInformation(root, nil, 0, nil, nil, nil, &fs[0], uint32(len(fs))) != nil || !strings.EqualFold(windows.UTF16ToString(fs[:]), "NTFS") {
		return "", ErrUnconfirmed
	}
	var dirs []windows.Handle
	defer func() {
		for i := len(dirs) - 1; i >= 0; i-- {
			if windows.CloseHandle(dirs[i]) != nil {
				result = ""
				err = ErrUnconfirmed
			}
		}
	}()
	segments := strings.Split(path[3:], `\`)
	parent := path[:3]
	// Pin root and ancestry top-down without following reparses. No state directory
	// is traversed and no sentinel/ACL/write is created. Returned facts are still
	// point-in-time observations, not permission to execute a file after release.
	for i := 0; i < len(segments); i++ {
		if ctx.Err() != nil {
			return "", ErrUnconfirmed
		}
		p, e := windows.UTF16PtrFromString(parent)
		if e != nil {
			return "", ErrUnconfirmed
		}
		h, e := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if e != nil {
			return "", ErrUnconfirmed
		}
		dirs = append(dirs, h)
		if !finalMatches(h, parent, true) {
			return "", ErrUnconfirmed
		}
		if i < len(segments)-1 {
			if !strings.HasSuffix(parent, `\`) {
				parent += `\`
			}
			parent += segments[i]
		}
	}
	p, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return "", ErrUnconfirmed
	}
	h, e := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return "", ErrUnconfirmed
	}
	f := os.NewFile(uintptr(h), path)
	if f == nil {
		_ = windows.CloseHandle(h)
		return "", ErrUnconfirmed
	}
	defer func() {
		if f.Close() != nil {
			result = ""
			err = ErrUnconfirmed
		}
	}()
	if !finalMatches(h, path, false) {
		return "", ErrUnconfirmed
	}
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() < 1 || st.Size() > 64<<20 {
		return "", ErrUnconfirmed
	}
	hash := sha256.New()
	buffer := make([]byte, 64<<10)
	var count int64
	for {
		if ctx.Err() != nil {
			return "", ErrUnconfirmed
		}
		n, e := f.Read(buffer)
		if n > 0 {
			count += int64(n)
			if count > st.Size() {
				return "", ErrUnconfirmed
			}
			_, _ = hash.Write(buffer[:n])
		}
		if e == io.EOF {
			break
		}
		if e != nil || n == 0 {
			return "", ErrUnconfirmed
		}
	}
	if count != st.Size() || !finalMatches(h, path, false) || ctx.Err() != nil {
		return "", ErrUnconfirmed
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
