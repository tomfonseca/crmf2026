//go:build windows

package setupstage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"github.com/crmf/crmf/internal/setupbundle"
	"golang.org/x/sys/windows"
)

// ONLY the old deliberately uncontained inheritance control. Production launch
// has NO root-only nativeChild fallback; this helper is confined to TEST source.
type fixtureUncontainedChild struct{ handle windows.Handle }

func (p *fixtureUncontainedChild) wait() (uint32, error) {
	s, e := windows.WaitForSingleObject(p.handle, windows.INFINITE)
	if e != nil || s != windows.WAIT_OBJECT_0 {
		return 0, ErrActive
	}
	var code uint32
	if windows.GetExitCodeProcess(p.handle, &code) != nil {
		return 0, ErrActive
	}
	return code, nil
}
func (p *fixtureUncontainedChild) close() error { return windows.CloseHandle(p.handle) }

const treeLeafExecutable = "CRMF-tree-leaf-fixture.exe"

func treeLeaf() int {
	// Bounded synthetic child; never wait forever or require kill on test failure.
	if len(os.Args) != 1 {
		return 60
	}
	if os.WriteFile("tree-leaf-ready", []byte("public synthetic ready"), 0600) != nil {
		return 61
	}
	for i := 0; i < 400; i++ {
		if data, err := os.ReadFile("tree-leaf-release"); err == nil && string(data) == "public synthetic release" {
			return 0
		}
		time.Sleep(25 * time.Millisecond)
	}
	return 62
}
func spawnTreeLeaf() int {
	self, err := os.Executable()
	if err != nil {
		return 63
	}
	app, err := windows.UTF16PtrFromString(filepath.Join(filepath.Dir(self), treeLeafExecutable))
	if err != nil {
		return 64
	}
	command, err := windows.UTF16FromString(windows.EscapeArg(filepath.Join(filepath.Dir(self), treeLeafExecutable)))
	if err != nil {
		return 65
	}
	startup := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{}))}
	var process windows.ProcessInformation
	// Ordinary child AUTOMATICALLY inherits the production job. No breakaway,
	// inherited handles, forced termination, service, CLR or installation effect.
	if windows.CreateProcess(app, &command[0], nil, nil, false, 0, nil, nil, &startup, &process) != nil {
		return 66
	}
	if windows.CloseHandle(process.Thread) != nil || windows.CloseHandle(process.Process) != nil {
		return 67
	}
	return 0 // root exits while the descendant is still active
}

func TestNativeJobWaitsForDescendantAfterRootExit(t *testing.T) {
	root := t.TempDir()
	runtimeDir := filepath.Join(root, "runtime")
	temp := filepath.Join(root, "temp")
	for _, p := range []string{runtimeDir, temp} {
		if os.Mkdir(p, 0700) != nil {
			t.Fatal("fixture directory")
		}
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{fixtureExecutable, treeLeafExecutable} {
		if os.WriteFile(filepath.Join(runtimeDir, name), image, 0600) != nil {
			t.Fatal("fixture copy")
		}
	}
	data, err := json.Marshal(fixtureCase{Temp: temp, Tree: true})
	if err != nil || os.WriteFile(filepath.Join(runtimeDir, "fixture-case.json"), data, 0600) != nil {
		t.Fatal("public case")
	}
	release := func() {
		_ = os.WriteFile(filepath.Join(runtimeDir, "tree-leaf-release"), []byte("public synthetic release"), 0600)
	}
	defer release()
	original, err := launch(context.Background(), filepath.Join(runtimeDir, fixtureExecutable), temp)
	if err != nil {
		t.Fatal("atomic contained launch", err)
	}
	process := original.(*nativeChild)
	status, err := windows.WaitForSingleObject(process.handle, 10000)
	if err != nil || status != windows.WAIT_OBJECT_0 {
		t.Fatal("fixture root exit unconfirmed; no kill/restart")
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err = os.Stat(filepath.Join(runtimeDir, "tree-leaf-ready")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("descendant did not signal")
		}
		time.Sleep(10 * time.Millisecond)
	}
	active, err := jobActive(process.job)
	if err != nil || active == 0 {
		t.Fatal("root gone but descendant not bound to SAME native job")
	}
	if checkJobPolicy(process.job) != nil {
		t.Fatal("unexpected destructive/breakaway policy")
	}
	returned := make(chan error, 1)
	go func() {
		code, err := process.wait()
		if err == nil && code != 0 {
			err = ErrActive
		}
		returned <- err
	}()
	select {
	case <-returned:
		t.Fatal("root exit released descendant guard")
	case <-time.After(100 * time.Millisecond):
	}
	release()
	select {
	case err := <-returned:
		if err != nil {
			t.Fatal("original tree did not quiesce", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("tree exit unconfirmed; not killed/restarted")
	}
	if process.treeQuiescent() != nil || process.close() != nil || process.close() != nil {
		t.Fatal("confirmed tree close")
	}
}

// Explicit in-memory store adapter with ONLY a copied Go fixture as the child.
// No machine custody/public publisher bypass is exposed by production APIs.
type fixtureNativeSessionStore struct {
	*fakeStore
	worker, temp string
	started      chan child
}

func (s *fixtureNativeSessionStore) start(ctx context.Context) (child, error) {
	s.starts++
	original, err := launch(ctx, s.worker, s.temp)
	if s.started != nil {
		s.started <- original
	}
	return original, err
}
func TestLiveContinuationKeepsNativeScopeAndOriginalStore(t *testing.T) {
	root := t.TempDir()
	runtimeDir := filepath.Join(root, "runtime")
	temp := filepath.Join(root, "temp")
	for _, p := range []string{runtimeDir, temp} {
		if os.Mkdir(p, 0700) != nil {
			t.Fatal("fixture directory")
		}
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	worker := filepath.Join(runtimeDir, fixtureExecutable)
	if os.WriteFile(worker, image, 0600) != nil {
		t.Fatal("fixture copy")
	}
	body, _ := json.Marshal(fixtureCase{Temp: temp})
	if os.WriteFile(filepath.Join(runtimeDir, "fixture-case.json"), body, 0600) != nil {
		t.Fatal("public case")
	}
	source, pins := payloadFixture()
	s := &fixtureNativeSessionStore{fakeStore: fake(), worker: worker, temp: temp}
	l, err := prepare(context.Background(), source, pins, func(setupbundle.Report) (store, error) { return s, nil })
	if err != nil {
		t.Fatal(err)
	}
	if l.RunContinuable(context.Background()) != nil {
		t.Fatal("native first session")
	}
	old := l.retained.(*nativeChild)
	if old.treeQuiescent() != nil || old.closed || s.closes != 0 {
		t.Fatal("native job/store not retained")
	}
	next, err := l.Next(context.Background())
	if err != nil || !old.closed || old.job != 0 || s.closes != 0 {
		t.Fatal("native transfer not bounded by live original")
	}
	if next.RunContinuable(context.Background()) != nil {
		t.Fatal("native next graphical-session fixture")
	}
	if s.starts != 2 || s.writes != 8 || next.retained == old || next.retained.(*nativeChild).treeQuiescent() != nil {
		t.Fatal("native scope replayed/reset")
	}
	if next.Close() != nil || s.closes != 1 {
		t.Fatal("original store close")
	}
}

func TestNativeJobQueryUnknownNeverMeansEmpty(t *testing.T) {
	if _, err := jobActive(0); err != ErrActive {
		t.Fatal("nil job accepted")
	}
	if _, err := jobActive(windows.InvalidHandle); err != ErrActive {
		t.Fatal("invalid job accepted")
	}
	if checkJobPolicy(windows.InvalidHandle) != ErrActive {
		t.Fatal("unknown policy accepted")
	}
	if (&nativeChild{rootExited: true}).treeQuiescent() != ErrActive {
		t.Fatal("root exit alone accepted")
	}
}
