//go:build windows

package setupstage

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode/utf16"
	"unsafe"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/setupbundle"
	"github.com/crmf/crmf/internal/setuppublisher"
	"golang.org/x/sys/windows"
)

const directorySD = "O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
const fileSD = "O:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)"
const fileAllAccess = 0x001f01ff // FILE_ALL_ACCESS (winnt.h).

type nativeStore struct {
	root           string
	parents        *privatefs.ParentLease
	programData    windows.Handle
	directories    []windows.Handle
	guards         map[string]*os.File
	pins           []setupbundle.Entry
	runtimeReady   bool
	admission      *os.File
	attempt        *os.File
	evidenceGuards []*os.File
	closed         bool
	closeErr       error
}

func nativeFactory(report setupbundle.Report) (store, error) {
	if !windows.GetCurrentProcessToken().IsElevated() || windows.RtlGetVersion().MajorVersion < 10 {
		return nil, ErrStage
	}
	parent, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil || !canonicalLocal(parent) {
		return nil, ErrStage
	}
	staged := &nativeStore{guards: make(map[string]*os.File)}
	if err = staged.pinParents(parent); err != nil {
		_ = staged.close()
		return nil, ErrStage
	}
	var random [16]byte
	if _, err = rand.Read(random[:]); err != nil {
		_ = staged.close()
		return nil, ErrStage
	}
	staged.root = filepath.Join(parent, "CRMF-Loader-Stage-"+hex.EncodeToString(random[:]))
	if !canonicalLocal(filepath.Join(staged.root, "runtime", setupbundle.Names()[0])) {
		_ = staged.close()
		return nil, ErrStage
	}
	// Permanent CreateNew admission before the attempt directory. Existing or
	// uncertain evidence blocks ALL fresh attempts, even after a parent crash.
	// Renewal/consultation is a separate future lifecycle, never automatic reset.
	admissionPath := filepath.Join(parent, "CRMF-Loader-Admission-v1.json")
	admission, createErr := createPrivate(admissionPath)
	if createErr != nil {
		_ = staged.close()
		return nil, ErrStage
	}
	data := document(struct {
		Schema  int                `json:"schema_version"`
		Attempt string             `json:"attempt_directory"`
		Bundle  setupbundle.Report `json:"bundle"`
	}{1, filepath.Base(staged.root), report})
	_, writeErr := admission.Write(data)
	syncErr := admission.Sync()
	closeErr := admission.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil {
		_ = staged.close()
		return nil, ErrStage
	}
	staged.admission, err = guardFile(admissionPath)
	if err != nil {
		_ = staged.close()
		return nil, ErrStage
	}
	if staged.newDirectory(staged.root) != nil {
		_ = staged.close()
		return nil, ErrStage
	}
	staged.attempt, err = attemptLock(filepath.Join(staged.root, "loader-attempt.lock"), true)
	if err != nil {
		_ = staged.close()
		return nil, ErrStage
	}
	return staged, nil
}

// Reject UNC/extended/ADS/relative paths BEFORE any filesystem/network API.
func canonicalLocal(path string) bool {
	if len(path) < 3 {
		return false
	}
	driveLetter := path[0] >= 'A' && path[0] <= 'Z' || path[0] >= 'a' && path[0] <= 'z'
	if len(path) >= 240 || !driveLetter || path[1:3] != `:\` || strings.ContainsAny(path[2:], ":/;\x00\r\n\"<>|?*") || filepath.Clean(path) != path {
		return false
	}
	for _, r := range path {
		if r < 32 {
			return false
		}
	}
	for _, part := range strings.Split(path[3:], `\`) {
		if part == "" {
			if len(path) != 3 {
				return false
			}
			continue
		}
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
		base := strings.ToUpper(strings.TrimRight(strings.SplitN(part, ".", 2)[0], " "))
		switch base {
		case "COM¹", "COM²", "COM³", "LPT¹", "LPT²", "LPT³":
			return false
		}
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9' {
			return false
		}
	}
	return true
}

func (s *nativeStore) pinParents(path string) error {
	// Acquire the existing native ancestor + nonempty OS-anchor capability.
	// Never admit ProgramData's ordinary create/metadata rights by ACL alone.
	known, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, windows.KF_FLAG_DEFAULT_PATH)
	anchored := err == nil && strings.EqualFold(path, known)
	if anchored {
		if s.parents != nil {
			return ErrStage
		}
		s.parents, err = privatefs.AcquireParents(filepath.Join(known, "CRMF-Loader-prospective"))
		if err != nil || s.parents == nil {
			return ErrStage
		}
	}
	volume := filepath.VolumeName(path) + `\`
	name, err := windows.UTF16PtrFromString(volume)
	if err != nil || windows.GetDriveType(name) != windows.DRIVE_FIXED {
		return ErrStage
	}
	var filesystem [64]uint16
	if windows.GetVolumeInformation(name, nil, 0, nil, nil, nil, &filesystem[0], uint32(len(filesystem))) != nil || windows.UTF16ToString(filesystem[:]) != "NTFS" {
		return ErrStage
	}
	current := volume
	if s.pinDirectory(current, false) != nil {
		return ErrStage
	}
	for _, part := range strings.Split(strings.TrimPrefix(path, volume), `\`) {
		if part == "" {
			continue
		}
		current = filepath.Join(current, part)
		if anchored && strings.EqualFold(current, known) {
			h, err := openDirectory(current)
			if err != nil {
				return ErrStage
			}
			s.directories = append(s.directories, h)
			s.programData = h
			if !securityMode(h, false, true) {
				return ErrStage
			}
		} else if s.pinDirectory(current, false) != nil {
			return ErrStage
		}
	}
	return nil
}

func security(handle windows.Handle, private bool) bool { return securityMode(handle, private, false) }
func securityMode(handle windows.Handle, private, anchoredProgramData bool) bool {
	sd, err := windows.GetSecurityInfo(handle, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	return err == nil && trustedDescriptorMode(sd, private, anchoredProgramData)
}

// Native parsing is exercised using synthetic descriptors, not host ACL edits.
func trustedDescriptor(sd *windows.SECURITY_DESCRIPTOR, private bool) bool {
	return trustedDescriptorMode(sd, private, false)
}
func trustedDescriptorMode(sd *windows.SECURITY_DESCRIPTOR, private, anchoredProgramData bool) bool {
	if sd == nil {
		return false
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil {
		return false
	}
	trusted := func(sid *windows.SID) bool {
		if sid == nil {
			return false
		}
		if sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) || sid.IsWellKnown(windows.WinLocalSystemSid) {
			return true
		}
		return !private && sid.String() == "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"
	}
	if !trusted(owner) {
		return false
	}
	control, _, err := sd.Control()
	if err != nil || private && control&windows.SE_DACL_PROTECTED == 0 {
		return false
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil || acl.AceCount == 0 || acl.AceCount > 64 || private && acl.AceCount != 2 {
		return false
	}
	seenSystem, seenAdmin := false, false
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) != nil || ace == nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return false
		}
		if !private && ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 {
			continue
		}
		// #nosec G103 -- GetAce returns a kernel-validated inline SID.
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if private {
			if !trusted(sid) || uint32(ace.Mask) != fileAllAccess || ace.Header.AceFlags & ^byte(windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE) != 0 {
				return false
			}
			if sid.IsWellKnown(windows.WinLocalSystemSid) {
				if seenSystem {
					return false
				}
				seenSystem = true
			}
			if sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
				if seenAdmin {
					return false
				}
				seenAdmin = true
			}
		} else {
			danger := uint32(windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER | windows.FILE_WRITE_DATA | windows.FILE_WRITE_EA | windows.FILE_WRITE_ATTRIBUTES | windows.GENERIC_WRITE | windows.GENERIC_ALL | 0x40)
			if anchoredProgramData {
				danger &^= windows.FILE_WRITE_DATA | windows.FILE_WRITE_EA | windows.FILE_WRITE_ATTRIBUTES
			}
			if !trusted(sid) && uint32(ace.Mask)&danger != 0 {
				return false
			}
		}
	}
	return !private || seenSystem && seenAdmin
}

func directoryHandle(path string, private bool) (windows.Handle, error) {
	h, err := openDirectory(path)
	if err != nil {
		return 0, ErrStage
	}
	if !security(h, private) {
		_ = windows.CloseHandle(h)
		return 0, ErrStage
	}
	return h, nil
}

// FILE_READ_DATA is FILE_LIST_DIRECTORY for a directory. Metadata-only access
// did NOT enforce no-share-delete in the native regression; keep data access.
func openDirectory(path string) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, ErrStage
	}
	h, err := windows.CreateFile(name, windows.FILE_READ_DATA|windows.FILE_READ_ATTRIBUTES|windows.READ_CONTROL, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, ErrStage
	}
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &info) != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		_ = windows.CloseHandle(h)
		return 0, ErrStage
	}
	return h, nil
}

func (s *nativeStore) pinDirectory(path string, private bool) error {
	h, err := directoryHandle(path, private)
	if err != nil {
		return ErrStage
	}
	s.directories = append(s.directories, h)
	return nil
}

func attributes(text string) (*windows.SecurityAttributes, error) {
	sd, err := windows.SecurityDescriptorFromString(text)
	if err != nil {
		return nil, ErrStage
	}
	return &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}, nil
}

func (s *nativeStore) newDirectory(path string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ErrStage
	}
	attr, err := attributes(directorySD)
	if err != nil || windows.CreateDirectory(name, attr) != nil {
		return ErrStage
	}
	return s.pinDirectory(path, true)
}

func createPrivate(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, ErrStage
	}
	attr, err := attributes(fileSD)
	if err != nil {
		return nil, ErrStage
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.READ_CONTROL, windows.FILE_SHARE_READ, attr, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, ErrStage
	}
	file := os.NewFile(uintptr(h), path)
	if file == nil {
		_ = windows.CloseHandle(h)
		return nil, ErrStage
	}
	if !security(h, true) {
		_ = file.Close()
		return nil, ErrStage
	}
	return file, nil
}

func (s *nativeStore) evidence(name string, data []byte) error {
	if !evidenceName(name) {
		return ErrStage
	}
	if len(data) > 4096 {
		return ErrStage
	}
	file, err := createPrivate(filepath.Join(s.root, name))
	if err != nil {
		return ErrStage
	}
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	closeErr := file.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil {
		return ErrStage
	}
	return nil
}

type contextReader struct {
	context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func (s *nativeStore) write(ctx context.Context, pin setupbundle.Entry, reader io.Reader) error {
	known := false
	for _, name := range setupbundle.Names() {
		if pin.Name == name {
			known = true
		}
	}
	if !known || pin.Size <= 0 || pin.Size > setupbundle.MaxFile {
		return ErrStage
	}
	if !s.runtimeReady {
		if s.newDirectory(filepath.Join(s.root, "runtime")) != nil || s.newDirectory(filepath.Join(s.root, "temp")) != nil {
			return ErrStage
		}
		s.runtimeReady = true
	}
	file, err := createPrivate(filepath.Join(s.root, "runtime", pin.Name))
	if err != nil {
		return ErrStage
	}
	digest := sha256.New()
	count, writeErr := io.Copy(io.MultiWriter(file, digest), io.LimitReader(contextReader{ctx, reader}, pin.Size+1))
	syncErr := file.Sync()
	closeErr := file.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil || count != pin.Size || hex.EncodeToString(digest.Sum(nil)) != pin.SHA256 {
		return ErrStage
	}
	return nil
}

func guardFile(path string) (*os.File, error) {
	file, err := openReadGuard(path)
	if err != nil {
		return nil, ErrStage
	}
	if !security(windows.Handle(file.Fd()), true) {
		_ = file.Close()
		return nil, ErrStage
	}
	return file, nil
}

func openReadGuard(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, ErrStage
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.READ_CONTROL, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err // internal: preserve authoritative ERROR_FILE_NOT_FOUND only
	}
	file := os.NewFile(uintptr(h), path)
	if file == nil {
		_ = windows.CloseHandle(h)
		return nil, ErrStage
	}
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &info) != nil || info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 || info.NumberOfLinks != 1 {
		_ = file.Close()
		return nil, ErrStage
	}
	return file, nil
}

func (s *nativeStore) seal(pins []setupbundle.Entry) error {
	s.pins = append([]setupbundle.Entry(nil), pins...)
	for _, pin := range pins {
		file, err := guardFile(filepath.Join(s.root, "runtime", pin.Name))
		if err != nil {
			return ErrStage
		}
		s.guards[pin.Name] = file
	}
	return s.recheck()
}

func (s *nativeStore) recheck() error {
	if s.closed || s.attempt == nil {
		return ErrStage
	}
	var lockInfo windows.ByHandleFileInformation
	lockHandle := windows.Handle(s.attempt.Fd())
	if windows.GetFileInformationByHandle(lockHandle, &lockInfo) != nil || lockInfo.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 || lockInfo.NumberOfLinks != 1 || !security(lockHandle, true) {
		return ErrStage
	}
	for i, h := range s.directories {
		var info windows.ByHandleFileInformation
		if windows.GetFileInformationByHandle(h, &info) != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || !securityMode(h, i >= len(s.directories)-3, s.parents != nil && h == s.programData) {
			return ErrStage
		}
	}
	if len(s.pins) != 8 || len(s.guards) != len(s.pins) {
		return ErrStage
	}
	root, err := os.Open(filepath.Join(s.root, "runtime"))
	if err != nil {
		return ErrStage
	}
	entries, readErr := root.ReadDir(9)
	closeErr := root.Close()
	if readErr != nil && readErr != io.EOF || closeErr != nil || len(entries) != 8 {
		return ErrStage
	}
	for _, entry := range entries {
		if _, ok := s.guards[entry.Name()]; !ok || !entry.Type().IsRegular() {
			return ErrStage
		}
	}
	for _, pin := range s.pins {
		file := s.guards[pin.Name]
		if file == nil || !security(windows.Handle(file.Fd()), true) {
			return ErrStage
		}
		var info windows.ByHandleFileInformation
		if windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &info) != nil || info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 || info.NumberOfLinks != 1 {
			return ErrStage
		}
		digest := sha256.New()
		count, err := io.Copy(digest, io.NewSectionReader(file, 0, pin.Size+1))
		if err != nil || count != pin.Size || hex.EncodeToString(digest.Sum(nil)) != pin.SHA256 {
			return ErrStage
		}
	}
	return nil
}

func (s *nativeStore) close() error {
	if s.closed {
		return s.closeErr
	}
	s.closed = true
	var failed bool
	if s.admission != nil && s.admission.Close() != nil {
		failed = true
	}
	for _, file := range s.guards {
		if file.Close() != nil {
			failed = true
		}
	}
	for _, file := range s.evidenceGuards {
		if file.Close() != nil {
			failed = true
		}
	}
	for i := len(s.directories) - 1; i >= 0; i-- {
		if windows.CloseHandle(s.directories[i]) != nil {
			failed = true
		}
	}
	// Release independent parent/anchor custody only after clean stage guards.
	if !failed && s.parents != nil {
		failed = s.parents.Close() != nil
	}
	// Release actuator exclusion LAST and only after known clean guard close.
	if !failed && s.attempt != nil {
		failed = s.attempt.Close() != nil
	}
	if failed {
		s.closeErr = ErrStage
		uncertain.Store(s, s)
	}
	return s.closeErr
}

// Only OS-derived paths and this attempt's private temp appear in the child env.
// Parent APPDOMAIN/COMPLUS/DOTNET/proxy/credential variables are not inherited.
func environment(windowsDirectory, temp string) ([]uint16, error) {
	if !canonicalLocal(windowsDirectory) || !canonicalLocal(temp) {
		return nil, ErrStage
	}
	// KnownFolder APIs expand %SystemDrive% even for OS-owned default paths.
	// Derive it from GetWindowsDirectory, never the caller environment.
	rows := []string{"PATH=" + filepath.Join(windowsDirectory, "System32"), "SystemDrive=" + filepath.VolumeName(windowsDirectory), "SystemRoot=" + windowsDirectory, "TEMP=" + temp, "TMP=" + temp, "WINDIR=" + windowsDirectory}
	sort.Slice(rows, func(i, j int) bool { return strings.ToUpper(rows[i]) < strings.ToUpper(rows[j]) })
	// UTF16FromString rejects embedded NULs; an environment block needs them.
	return utf16.Encode([]rune(strings.Join(rows, "\x00") + "\x00\x00")), nil
}

type nativeChild struct {
	handle, job, uncertainThread windows.Handle
	rootExited, closed           bool
	closeErr                     error
}

func (p *nativeChild) wait() (uint32, error) {
	if p.closed {
		return 0, ErrActive
	}
	status, err := windows.WaitForSingleObject(p.handle, windows.INFINITE)
	if err != nil || status != windows.WAIT_OBJECT_0 {
		return 0, ErrActive
	}
	var code uint32
	if windows.GetExitCodeProcess(p.handle, &code) != nil {
		return 0, ErrActive
	}
	p.rootExited = true
	if waitJobEmpty(p.job) != nil {
		return 0, ErrActive
	}
	return code, nil
}
func (p *nativeChild) close() error {
	if p.closed {
		return p.closeErr
	}
	if p.treeQuiescent() != nil {
		return ErrActive
	}
	p.closed = true
	if windows.CloseHandle(p.handle) != nil {
		p.closeErr = ErrActive
		return p.closeErr
	}
	if windows.CloseHandle(p.job) != nil {
		p.closeErr = ErrActive
	} else {
		p.job = 0
		p.handle = 0
	}
	return p.closeErr
}

func (s *nativeStore) start(ctx context.Context) (child, error) {
	// Same source-compiled publisher as self admission; not any Windows-trusted
	// signer. Operational approval, pre-UAC ancestry and lifecycle remain separate.
	worker := filepath.Join(s.root, "runtime", setupbundle.Names()[0])
	if ctx.Err() != nil || !windows.GetCurrentProcessToken().IsElevated() || s.recheck() != nil {
		return nil, ErrStage
	}
	admission, err := setuppublisher.AdmitWorker(ctx, worker)
	if err != nil {
		return nil, ErrStage
	}
	process, startErr := launch(ctx, worker, filepath.Join(s.root, "temp"))
	// Existing staging read guards continue protecting the SAME worker bytes.
	if admission.Close() != nil {
		return process, ErrStage
	}
	return process, startErr
}

// Internal process primitive; production caller must hold/verify staging custody
// and admit distribution first. Tests call it ONLY with a copied Go test fixture.
func launch(ctx context.Context, worker, temp string) (child, error) {
	if ctx == nil || ctx.Err() != nil || !canonicalLocal(worker) || !canonicalLocal(temp) {
		return nil, ErrStage
	}
	windir, err := windows.GetWindowsDirectory()
	if err != nil {
		return nil, ErrStage
	}
	env, err := environment(windir, temp)
	if err != nil {
		return nil, ErrStage
	}
	application, err := windows.UTF16PtrFromString(worker)
	if err != nil {
		return nil, ErrStage
	}
	command, err := windows.UTF16FromString(windows.EscapeArg(worker))
	if err != nil {
		return nil, ErrStage
	}
	directory, err := windows.UTF16PtrFromString(filepath.Dir(worker))
	if err != nil {
		return nil, ErrStage
	}
	// An unnamed non-inheritable job with DEFAULT zero limits. Do not set kill
	// or breakaway flags. Attribute assignment is atomic with process creation.
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, ErrStage
	}
	owned := true
	defer func() {
		if owned {
			if windows.CloseHandle(job) != nil {
				uncertain.Store(job, job)
			}
		}
	}()
	if checkJobPolicy(job) != nil {
		return nil, ErrStage
	}
	attributes, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, ErrStage
	}
	defer attributes.Delete()
	jobs := [1]windows.Handle{job}
	var pin runtime.Pinner
	pin.Pin(&jobs[0])
	defer pin.Unpin()
	if attributes.Update(attributeJobList, unsafe.Pointer(&jobs[0]), unsafe.Sizeof(jobs)) != nil {
		return nil, ErrStage
	}
	startup := windows.StartupInfoEx{StartupInfo: windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfoEx{}))}, ProcThreadAttributeList: attributes.List()}
	var process windows.ProcessInformation
	// Allocate retention BEFORE launch, so no later allocation loses a writer.
	result := &nativeChild{job: job}
	// No shell, PATH selector, supplied args, credentials or inherited handles.
	if ctx.Err() != nil {
		return nil, ErrStage
	}
	err = windows.CreateProcess(application, &command[0], nil, nil, false, windows.CREATE_UNICODE_ENVIRONMENT|windows.EXTENDED_STARTUPINFO_PRESENT, &env[0], directory, &startup.StartupInfo, &process)
	runtime.KeepAlive(env)
	runtime.KeepAlive(jobs)
	runtime.KeepAlive(attributes)
	if err != nil {
		return nil, ErrStage
	}
	result.handle = process.Process
	owned = false
	if windows.CloseHandle(process.Thread) != nil {
		result.uncertainThread = process.Thread
		result.closed = true
		result.closeErr = ErrActive
		return result, ErrStage
	}
	return result, nil
}
