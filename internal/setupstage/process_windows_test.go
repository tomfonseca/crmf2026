//go:build windows

package setupstage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const fixtureExecutable = "CRMF-worker-fixture.exe"

var fixtureMarker = []byte("CRMF_PUBLIC_SYNTHETIC_HANDOFF_MARKER")

type fixtureCase struct {
	Handle   uintptr `json:"handle"`
	Visible  bool    `json:"visible"`
	Temp     string  `json:"temp"`
	Tree     bool    `json:"tree,omitempty"`
	ExitCode uint32  `json:"exit_code,omitempty"`
}

// This branch exists only in a Go TEST binary. No production option/env switch.
// It never loads CLR, opens installed state, changes ACLs, elevates or uses ERP.
func TestMain(m *testing.M) {
	// This suite must never become an elevated installation/custody test.
	if windows.GetCurrentProcessToken().IsElevated() {
		os.Exit(40)
	}
	if strings.EqualFold(filepath.Base(os.Args[0]), treeLeafExecutable) {
		os.Exit(treeLeaf())
	}
	if strings.EqualFold(filepath.Base(os.Args[0]), fixtureExecutable) {
		os.Exit(fixtureWorker())
	}
	os.Exit(m.Run())
}

func fixtureWorker() int {
	if len(os.Args) != 1 {
		return 30
	}
	data, err := os.ReadFile("fixture-case.json")
	if err != nil || len(data) > 4096 {
		return 31
	}
	var test fixtureCase
	if json.Unmarshal(data, &test) != nil {
		return 32
	}
	allowed := map[string]bool{"PATH": true, "SYSTEMDRIVE": true, "SYSTEMROOT": true, "TEMP": true, "TMP": true, "WINDIR": true}
	for _, row := range os.Environ() {
		key, _, ok := strings.Cut(row, "=")
		if !ok || !allowed[strings.ToUpper(key)] {
			return 33
		}
		delete(allowed, strings.ToUpper(key))
	}
	if len(allowed) != 0 || filepath.Clean(os.TempDir()) != test.Temp {
		return 34
	}
	peek := windows.NewLazySystemDLL("kernel32.dll").NewProc("PeekNamedPipe")
	buffer := make([]byte, len(fixtureMarker))
	var read, available, remaining uint32
	status, _, _ := peek.Call(test.Handle, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), uintptr(unsafe.Pointer(&read)), uintptr(unsafe.Pointer(&available)), uintptr(unsafe.Pointer(&remaining)))
	visible := status != 0 && int(read) == len(fixtureMarker) && bytes.Equal(buffer, fixtureMarker)
	if visible != test.Visible {
		return 35
	}
	if test.ExitCode != 0 && test.ExitCode != ExitInitializationFailed {
		return 36
	}
	if test.Tree {
		if code := spawnTreeLeaf(); code != 0 {
			return code
		}
	}
	return int(test.ExitCode)
}

func waitFixture(t *testing.T, process child) {
	t.Helper()
	result := make(chan error, 1)
	go func() {
		code, err := process.wait()
		if err == nil && code != 0 {
			err = errors.New("synthetic worker reported failure")
		}
		result <- err
	}()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
		if process.close() != nil {
			t.Fatal("fixture process handle close")
		}
	case <-time.After(15 * time.Second):
		t.Fatal("synthetic worker exit unconfirmed; not killed/restarted")
	}
}

func TestNativeProcessPrimitiveClosedEnvironmentAndNoInheritance(t *testing.T) {
	// Only this copied Go test executable runs, never nativeFactory or the WPF EXE.
	root := t.TempDir()
	runtimeDir := filepath.Join(root, "runtime space ç")
	temp := filepath.Join(root, "private temp ç")
	for _, dir := range []string{runtimeDir, temp} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	current, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile(current)
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(runtimeDir, fixtureExecutable)
	if os.WriteFile(executable, image, 0600) != nil {
		t.Fatal("copy synthetic test worker")
	}
	var reader, writer windows.Handle
	attr := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), InheritHandle: 1}
	if windows.CreatePipe(&reader, &writer, &attr, 4096) != nil {
		t.Fatal("synthetic marker pipe")
	}
	defer func() { _ = windows.CloseHandle(reader) }()
	output := os.NewFile(uintptr(writer), "synthetic-pipe")
	if output == nil {
		_ = windows.CloseHandle(writer)
		t.Fatal("marker writer")
	}
	_, writeErr := output.Write(fixtureMarker)
	closeErr := output.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatal("write marker")
	}
	writeCase := func(visible bool) {
		data, marshalErr := json.Marshal(fixtureCase{Handle: uintptr(reader), Visible: visible, Temp: temp})
		if marshalErr != nil || os.WriteFile(filepath.Join(runtimeDir, "fixture-case.json"), data, 0600) != nil {
			t.Fatal("fixture case")
		}
	}
	windir, err := windows.GetWindowsDirectory()
	if err != nil {
		t.Fatal(err)
	}
	env, err := environment(windir, temp)
	if err != nil {
		t.Fatal(err)
	}
	// Deliberately broad inheritance, ONLY as a positive control in this test file.
	writeCase(true)
	app, err := windows.UTF16PtrFromString(executable)
	if err != nil {
		t.Fatal(err)
	}
	command, err := windows.UTF16FromString(windows.EscapeArg(executable))
	if err != nil {
		t.Fatal(err)
	}
	directory, err := windows.UTF16PtrFromString(runtimeDir)
	if err != nil {
		t.Fatal(err)
	}
	startup := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{}))}
	var info windows.ProcessInformation
	if windows.CreateProcess(app, &command[0], nil, nil, true, windows.CREATE_UNICODE_ENVIRONMENT, &env[0], directory, &startup, &info) != nil {
		t.Fatal("positive inheritance control")
	}
	if windows.CloseHandle(info.Thread) != nil {
		t.Fatal("fixture thread handle")
	}
	waitFixture(t, &fixtureUncontainedChild{handle: info.Process})
	// Actual primitive: no args, no shell, explicit environment, inheritance false.
	t.Setenv("APPDOMAIN_MANAGER_ASM", "public-synthetic-value")
	t.Setenv("HTTP_PROXY", "http://synthetic.invalid")
	writeCase(false)
	process, err := launch(context.Background(), executable, temp)
	if err != nil {
		t.Fatal("native process primitive", err)
	}
	waitFixture(t, process)
	if _, err := launch(context.Background(), "relative.exe", temp); err == nil {
		t.Fatal("relative worker launched")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := launch(ctx, executable, temp); err == nil {
		t.Fatal("cancelled worker launched")
	}
}

func TestNativeReadGuardRejectsHardlinks(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "synthetic.dat")
	alias := filepath.Join(root, "synthetic-alias.dat")
	if os.WriteFile(target, []byte("public synthetic hardlink marker"), 0600) != nil {
		t.Fatal("fixture")
	}
	if err := os.Link(target, alias); err != nil {
		t.Skip("hardlink unsupported in temporary fixture", err)
	}
	guard, err := openReadGuard(target)
	if err == nil {
		_ = guard.Close()
		t.Fatal("hardlink accepted")
	}
}

func TestNativeReadAndDirectoryGuardPrimitives(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "synthetic.dat")
	original := []byte("public immutable synthetic marker")
	if os.WriteFile(path, original, 0600) != nil {
		t.Fatal("fixture bytes")
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	guard, err := openReadGuard(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = guard.Close() }()
	write, writeErr := windows.CreateFile(name, windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if writeErr == nil {
		_ = windows.CloseHandle(write)
		t.Fatal("read guard allowed write")
	}
	if !errors.Is(writeErr, windows.ERROR_SHARING_VIOLATION) {
		t.Fatal("write rejected for unexpected reason", writeErr)
	}
	if err := windows.DeleteFile(name); !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		t.Fatal("read guard did not prevent delete", err)
	}
	if guard.Close() != nil {
		t.Fatal("file guard close")
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, original) {
		t.Fatal("fixture changed")
	}
	dir := filepath.Join(root, "synthetic-parent")
	if os.Mkdir(dir, 0700) != nil {
		t.Fatal("directory fixture")
	}
	from, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		t.Fatal(err)
	}
	to, err := windows.UTF16PtrFromString(dir + "-renamed")
	if err != nil {
		t.Fatal(err)
	}
	directory, err := openDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	directoryClosed := false
	defer func() {
		if !directoryClosed {
			_ = windows.CloseHandle(directory)
		}
	}()
	if err := windows.MoveFileEx(from, to, 0); !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		t.Fatal("parent guard did not prevent rename", err)
	}
	if windows.CloseHandle(directory) != nil {
		t.Fatal("directory guard close")
	}
	directoryClosed = true
	if windows.MoveFileEx(from, to, 0) != nil {
		t.Fatal("fixture rename after guard close")
	}

}
