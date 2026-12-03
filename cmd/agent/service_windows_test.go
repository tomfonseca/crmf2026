//go:build windows

package main

import (
	"bytes"
	"context"
	"os"

	"github.com/crmf/crmf/internal/agent/runlog"
	"path/filepath"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/spool"
	"golang.org/x/sys/windows/svc"
)

// SCM channels are simulated; DPAPI/files/SQLite and synthetic TLS are real.
// No host service registration/control or ERP connection.
func TestSCMQueueLogicalLifecycleNativeCustody(t *testing.T) {
	root, roots, _ := serviceFixture(t, true)
	original := map[string][]byte{}
	for _, name := range []string{"config.json", "secrets.bin"} {
		b, e := os.ReadFile(filepath.Join(root, name))
		if e != nil {
			t.Fatal(e)
		}
		original[name] = b
	}
	requests := make(chan svc.ChangeRequest, 3)
	updates := make(chan svc.Status, 8)
	type result struct {
		specific bool
		code     uint32
	}
	done := make(chan result, 1)
	go func() {
		specific, code := (&queueService{root: root, roots: roots}).Execute(nil, requests, updates)
		done <- result{specific, code}
	}()
	wait := func(state svc.State) {
		t.Helper()
		select {
		case status := <-updates:
			if status.State != state {
				t.Fatalf("state %v wanted %v", status.State, state)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("SCM state timeout")
		}
	}
	wait(svc.StartPending)
	wait(svc.Running)
	requests <- svc.ChangeRequest{Cmd: svc.Interrogate}
	wait(svc.Running)
	requests <- svc.ChangeRequest{Cmd: svc.Stop}
	wait(svc.StopPending)
	select {
	case result := <-done:
		if result.specific || result.code != 0 {
			t.Fatal("unclean logical stop")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("stop timeout")
	}
	reopened, e := managed.Open(context.Background(), root)
	if e != nil {
		t.Fatal("lease not released", e)
	}
	_ = reopened.Close()
	for name, before := range original {
		after, e := os.ReadFile(filepath.Join(root, name))
		if e != nil || !bytes.Equal(before, after) {
			t.Fatal("operational logging changed original custody/configuration")
		}
	}
	if _, e := os.Stat(filepath.Join(root, "logs")); !os.IsNotExist(e) {
		t.Fatal("schema-1 inventory changed; rollback would break")
	}
	files, e := filepath.Glob(filepath.Join(runlog.Sidecar(root), "*.jsonl"))
	if e != nil || len(files) != 1 {
		t.Fatal("no bounded local log")
	}
	b, e := os.ReadFile(files[0])
	if e != nil || !bytes.Contains(b, []byte(`"event":"stopped"`)) || bytes.Contains(b, []byte("synthetic-only-password")) || bytes.Contains(b, []byte(root)) {
		t.Fatal("missing or unsafe service log")
	}
}
func TestSCMRefusesUnpairedWithoutNetwork(t *testing.T) {
	root, roots, _ := serviceFixture(t, false)
	updates := make(chan svc.Status, 4)
	specific, code := (&queueService{root: root, roots: roots}).Execute(nil, make(chan svc.ChangeRequest), updates)
	if !specific || code == 0 {
		t.Fatal("unpaired service started")
	}
}
func TestSCMStopsOnUnpreparedCaptureWithoutReextracting(t *testing.T) {
	root, roots, _ := serviceFixture(t, true)
	local, e := spool.Open(context.Background(), filepath.Join(root, "spool"), 101)
	if e != nil {
		t.Fatal(e)
	}
	lot, e := local.Begin(context.Background(), "2026-04-01")
	if e != nil {
		t.Fatal(e)
	}
	_, e = lot.Seal(context.Background())
	ce := local.Close()
	if e != nil || ce != nil {
		t.Fatal("fixture lot")
	}
	updates := make(chan svc.Status, 4)
	specific, code := (&queueService{root: root, roots: roots}).Execute(nil, make(chan svc.ChangeRequest), updates)
	if !specific || code == 0 {
		t.Fatal("unprepared capture bypassed")
	}
	local, e = spool.Open(context.Background(), filepath.Join(root, "spool"), 101)
	if e != nil {
		t.Fatal(e)
	}
	report, e := local.Inspect(context.Background())
	_ = local.Close()
	if e != nil || len(report.Lots) != 1 || len(report.Transfers) != 0 {
		t.Fatal("service changed capture/transfer state")
	}
}
