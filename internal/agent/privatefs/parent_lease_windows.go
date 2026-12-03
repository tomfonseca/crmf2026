//go:build windows

package privatefs

import (
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/sys/windows"
)

// ParentLease pins the ProgramData namespace for the lifetime of managed state.
// It does not change an ACL or make an existing installation adoptable.
// Callers must close it only AFTER all state/spool/database I/O has quiesced.
type ParentLease struct {
	mu      sync.Mutex
	handles []windows.Handle
	pinned  bool
	closed  bool
	err     error
}

var programDataPins struct {
	sync.Mutex
	once  sync.Once
	path  string
	count int
}

func programDataPath() string {
	programDataPins.once.Do(func() {
		// Ask Windows for the default machine folder, never an environment value
		// or a per-user redirected known-folder location.
		p, e := windows.KnownFolderPath(windows.FOLDERID_ProgramData, windows.KF_FLAG_DEFAULT_PATH)
		if e == nil && filepath.IsAbs(p) {
			programDataPins.path = filepath.Clean(p)
		}
	})
	return programDataPins.path
}

func pinnedProgramData(path string) bool {
	known := programDataPath()
	if known == "" || !strings.EqualFold(filepath.Clean(path), known) {
		return false
	}
	programDataPins.Lock()
	defer programDataPins.Unlock()
	return programDataPins.count > 0
}

// AcquireParents permits ProgramData's ordinary FILE_ADD_FILE ACE only while
// native handles prevent replacement of its ancestry AND keep it nonempty.
// FSCTL_SET_REPARSE_POINT rejects a nonempty directory; a pinned child is needed
// as well as sharing restrictions (which alone are not a general FSCTL gate).
// Other locations retain the original strict ancestor policy.
func AcquireParents(path string) (*ParentLease, error) {
	lease := &ParentLease{}
	root, e := filepath.Abs(path)
	known := programDataPath()
	if e != nil || known == "" {
		return nil, ErrPrivate
	}
	parent := filepath.Dir(root)
	inside := false
	for p := parent; ; p = filepath.Dir(p) {
		if strings.EqualFold(p, known) {
			inside = true
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	if !inside {
		return lease, nil
	}
	if !localPath(parent) {
		return nil, ErrPrivate
	}
	ok := false
	defer func() {
		if !ok {
			_ = lease.Close()
		}
	}()
	var parents []string
	for p := parent; ; p = filepath.Dir(p) {
		parents = append(parents, p)
		if filepath.Dir(p) == p {
			break
		}
	}
	// Open top-down: never descend through an unchecked reparse point.
	for i := len(parents) - 1; i >= 0; i-- {
		h, err := pinDirectory(parents[i])
		if err != nil {
			return nil, ErrPrivate
		}
		lease.handles = append(lease.handles, h)
	}
	// Existing OS-owned anchor only. Never create a sentinel or adopt a
	// user-owned directory. We hold but NEVER traverse this anchor.
	anchor, e := pinDirectory(filepath.Join(known, "Microsoft"))
	if e != nil {
		return nil, ErrPrivate
	}
	lease.handles = append(lease.handles, anchor)
	sd, e := windows.GetSecurityInfo(anchor, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if e != nil {
		return nil, ErrPrivate
	}
	owner, _, e := sd.Owner()
	installer, _, _, _ := windows.LookupSID("", `NT SERVICE\TrustedInstaller`)
	if e != nil || owner == nil || !owner.IsWellKnown(windows.WinLocalSystemSid) && !owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) && (installer == nil || !owner.Equals(installer)) {
		return nil, ErrPrivate
	}
	programDataPins.Lock()
	programDataPins.count++
	lease.pinned = true
	programDataPins.Unlock()
	if !trustedParents(root) {
		return nil, ErrPrivate
	}
	ok = true
	return lease, nil
}

func pinDirectory(path string) (windows.Handle, error) {
	p, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return 0, ErrPrivate
	}
	h, e := windows.CreateFile(p, windows.FILE_LIST_DIRECTORY|windows.FILE_READ_ATTRIBUTES|windows.READ_CONTROL, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return 0, ErrPrivate
	}
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &info) != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		_ = windows.CloseHandle(h)
		return 0, ErrPrivate
	}
	var final [32768]uint16
	n, nameErr := windows.GetFinalPathNameByHandle(h, &final[0], uint32(len(final)), 0)
	if nameErr != nil || n == 0 || n >= uint32(len(final)) || !strings.EqualFold(filepath.Clean(strings.TrimPrefix(windows.UTF16ToString(final[:n]), `\\?\`)), filepath.Clean(path)) {
		_ = windows.CloseHandle(h)
		return 0, ErrPrivate
	}
	return h, nil
}

func (p *ParentLease) Close() error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return p.err
	}
	p.closed = true
	// Revoke the exception BEFORE releasing any native handle, even if a
	// subsequent CloseHandle fails. Other leases have their own full pins.
	if p.pinned {
		programDataPins.Lock()
		programDataPins.count--
		p.pinned = false
		programDataPins.Unlock()
	}
	for i := len(p.handles) - 1; i >= 0; i-- {
		if windows.CloseHandle(p.handles[i]) != nil {
			p.err = ErrPrivate
		}
	}
	return p.err
}

func parentDangerousRights(mask uint32, pinned bool) bool {
	danger := uint32(windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER | 0x40 /* FILE_DELETE_CHILD */ | windows.FILE_WRITE_DATA | windows.GENERIC_ALL | windows.GENERIC_WRITE)
	if pinned {
		danger &^= windows.FILE_WRITE_DATA // FILE_ADD_FILE on a directory
	}
	return mask&danger != 0
}
