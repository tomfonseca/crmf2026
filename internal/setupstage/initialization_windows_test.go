//go:build windows

package setupstage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/setupbundle"
	"golang.org/x/sys/windows"
)

// Real atomic native job/process, synthetic personal store/Go worker only.
// Even typed74 cannot retire until its descendant has normally exited.
func TestNativeInitializationFailureWaitsEntireScopeThenClosesOriginalStore(t *testing.T) {
	root := t.TempDir()
	runtimeDir := filepath.Join(root, "runtime")
	temp := filepath.Join(root, "temp")
	for _, dir := range []string{runtimeDir, temp} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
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
		if err := os.WriteFile(filepath.Join(runtimeDir, name), image, 0600); err != nil {
			t.Fatal(err)
		}
	}
	body, err := json.Marshal(fixtureCase{Temp: temp, Tree: true, ExitCode: ExitInitializationFailed})
	if err != nil || os.WriteFile(filepath.Join(runtimeDir, "fixture-case.json"), body, 0600) != nil {
		t.Fatal("public case")
	}
	release := func() {
		_ = os.WriteFile(filepath.Join(runtimeDir, "tree-leaf-release"), []byte("public synthetic release"), 0600)
	}
	defer release()
	source, pins := payloadFixture()
	s := &fixtureNativeSessionStore{fakeStore: fake(), worker: filepath.Join(runtimeDir, fixtureExecutable), temp: temp, started: make(chan child, 1)}
	l, err := prepare(context.Background(), source, pins, func(setupbundle.Report) (store, error) { return s, nil })
	if err != nil {
		t.Fatal(err)
	}
	returned := make(chan error, 1)
	go func() { returned <- l.RunContinuable(context.Background()) }()
	var original child
	select {
	case original = <-s.started:
	case <-time.After(15 * time.Second):
		t.Fatal("original fixture start unknown; no kill/retry")
	}
	p, ok := original.(*nativeChild)
	if !ok {
		t.Fatal("native original not returned")
	}
	status, err := windows.WaitForSingleObject(p.handle, 10000)
	if err != nil || status != windows.WAIT_OBJECT_0 {
		t.Fatal("root exit unknown; no kill/retry")
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(runtimeDir, "tree-leaf-ready")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("descendant not ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if active, err := jobActive(p.job); err != nil || active == 0 || checkJobPolicy(p.job) != nil {
		t.Fatal("original descendant custody not confirmed")
	}
	select {
	case <-returned:
		t.Fatal("typed74/root exit retired while original descendant alive")
	case <-time.After(100 * time.Millisecond):
	}
	release()
	select {
	case err := <-returned:
		if err != ErrStage {
			t.Fatal("failure lost", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("original scope exit unconfirmed; no kill/retry")
	}
	if s.closes != 1 || s.starts != 1 || !p.closed || p.job != 0 || l.ReconciliationAvailable() || l.Paused() {
		t.Fatal("typed first failure not cleanly terminal after actual native scope exit")
	}
	if l.Close() != nil || s.closes != 1 {
		t.Fatal("terminal close repeated")
	}
}
