//go:build windows

package setupstage

import (
	"bytes"
	"io"
	"os"
	"path/filepath"

	"github.com/crmf/crmf/internal/setupbundle"
	"golang.org/x/sys/windows"
)

const attemptMarker = "CRMF/loader-attempt/v1\n"

// Native exclusive lock is separate from immutable read guards. Neither an
// absent PID nor a wire/journal boolean can substitute for owning this handle.
func attemptLock(path string, create bool) (*os.File, error) {
	var err error
	mode := uint32(windows.OPEN_EXISTING)
	var attr *windows.SecurityAttributes
	if create {
		mode = windows.CREATE_NEW
		attr, err = attributes(fileSD)
		if err != nil {
			return nil, ErrStage
		}
	}
	file, err := exclusiveAttemptFile(path, mode, attr)
	if err != nil {
		return nil, ErrStage
	}
	h := windows.Handle(file.Fd())
	ok := false
	defer func() {
		if !ok {
			if file.Close() != nil {
				uncertain.Store(file, file)
			}
		}
	}()
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &info) != nil || info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 || info.NumberOfLinks != 1 || !security(h, true) {
		return nil, ErrStage
	}
	if create {
		n, writeErr := file.WriteString(attemptMarker)
		if writeErr != nil || n != len(attemptMarker) || file.Sync() != nil {
			return nil, ErrStage
		}
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return nil, ErrStage
	}
	body, err := io.ReadAll(io.LimitReader(file, int64(len(attemptMarker)+1)))
	if err != nil || string(body) != attemptMarker {
		return nil, ErrStage
	}
	ok = true
	return file, nil
}

// Internal primitive shared with PERSONAL temporary-file exclusion fixtures.
// No custody admission is returned: attemptLock separately enforces machine SD.
func exclusiveAttemptFile(path string, mode uint32, attr *windows.SecurityAttributes) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, ErrStage
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.READ_CONTROL, 0, attr, mode, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(h), path)
	if file == nil {
		_ = windows.CloseHandle(h)
		return nil, ErrStage
	}
	return file, nil
}

func nativeRecoverPrepared(report setupbundle.Report) (result recoveryStore, resultErr error) {
	if !windows.GetCurrentProcessToken().IsElevated() || windows.RtlGetVersion().MajorVersion < 10 {
		return nil, ErrStage
	}
	parent, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil || !canonicalLocal(parent) {
		return nil, ErrStage
	}
	staged := &nativeStore{guards: make(map[string]*os.File)}
	ok := false
	defer func() {
		if !ok {
			if staged.close() != nil {
				uncertain.Store(staged, staged)
				result = nil
				resultErr = ErrStage
			}
		}
	}()
	if staged.pinParents(parent) != nil {
		return nil, ErrStage
	}
	staged.admission, err = openReadGuard(filepath.Join(parent, "CRMF-Loader-Admission-v1.json"))
	if err == windows.ERROR_FILE_NOT_FOUND {
		return nil, ErrNoOriginal
	}
	if err != nil || !security(windows.Handle(staged.admission.Fd()), true) {
		return nil, ErrStage
	}
	body, err := io.ReadAll(io.LimitReader(staged.admission, 4097))
	if err != nil {
		return nil, ErrStage
	}
	d, err := decodeAdmission(body, report)
	if err != nil {
		return nil, ErrStage
	}
	staged.root = filepath.Join(parent, d.Attempt)
	for _, path := range []string{staged.root, filepath.Join(staged.root, "runtime"), filepath.Join(staged.root, "temp")} {
		if staged.pinDirectory(path, true) != nil {
			return nil, ErrStage
		}
	}
	staged.attempt, err = attemptLock(filepath.Join(staged.root, "loader-attempt.lock"), false)
	if err != nil {
		return nil, ErrStage
	}
	// Unknown new files/versions must not silently acquire recovery semantics.
	entries, err := os.ReadDir(staged.root)
	if err != nil || len(entries) > 7 {
		return nil, ErrStage
	}
	for _, entry := range entries {
		switch entry.Name() {
		case "runtime", "temp":
			if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
				return nil, ErrStage
			}
		case "stage-intent.json", "stage-sealed.json", "handoff-intent.json", "handoff-result.json", "loader-attempt.lock":
			if !entry.Type().IsRegular() {
				return nil, ErrStage
			}
		default:
			return nil, ErrStage
		}
	}
	ok = true
	return staged, nil
}

func (s *nativeStore) readEvidence(name string) ([]byte, error) {
	switch name {
	case "stage-intent.json", "stage-sealed.json", "handoff-intent.json", "handoff-result.json":
	default:
		return nil, ErrStage
	}
	path := filepath.Join(s.root, name)
	file, err := openReadGuard(path)
	if err == windows.ERROR_FILE_NOT_FOUND {
		return nil, errEvidenceAbsent
	}
	if err != nil {
		return nil, ErrStage
	}
	s.evidenceGuards = append(s.evidenceGuards, file)
	if !security(windows.Handle(file.Fd()), true) {
		return nil, ErrStage
	}
	body, err := io.ReadAll(io.LimitReader(file, 4097))
	if err != nil || len(body) == 0 || len(body) > 4096 {
		return nil, ErrStage
	}
	return bytes.Clone(body), nil
}
