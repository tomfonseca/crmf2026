//go:build windows

package bootstrap

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/installer/serviceproof"
)

type fixtureServiceExecutor struct {
	registers, starts int
	err               error
}

func (f *fixtureServiceExecutor) Register(context.Context, serviceproof.Plan) error {
	f.registers++
	return f.err
}
func (f *fixtureServiceExecutor) Start(context.Context, serviceproof.Plan) error {
	f.starts++
	return f.err
}
func nativeServiceFixture(t *testing.T) (*Store, serviceproof.Plan) {
	t.Helper()
	s, e := Create(context.Background(), filepath.Join(t.TempDir(), "updater-service-fixture"), fixtureProfile())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = s.Close() })
	p := serviceproof.Plan{Service: serviceproof.Updater, Executable: `C:\Program Files\CRMF\updater.exe`, StateRoot: s.root, ExecutableSHA256: strings.Repeat("a", 64)}
	if !p.Valid() {
		t.Fatal("invalid fixture plan")
	}
	return s, p
}
func TestNativeServiceEntryRefusesMissingPublisherBeforeDispatch(t *testing.T) {
	ctx := context.Background()
	s, p := nativeServiceFixture(t)
	hash, _ := p.Digest()
	intent, e := s.BeginEffect(ctx, InstallUpdater, hash)
	if e != nil {
		t.Fatal(e)
	}
	// Actual public admission is negative-only. It must NOT reach SCM, inspect
	// installed binaries/services, import trust or consume a dispatch permission.
	if e = s.RegisterService(ctx, intent.ID, p, nil); !errors.Is(e, ErrState) {
		t.Fatal("unconfigured publisher admitted", e)
	}
	state, e := s.Inspect(ctx)
	if e != nil || state.NativeEffects[0].Attempted {
		t.Fatal("missing publisher consumed dispatch")
	}
}
func TestServiceExecutorConsumesExactlyOneOriginalDispatch(t *testing.T) {
	ctx := context.Background()
	s, p := nativeServiceFixture(t)
	hash, _ := p.Digest()
	intent, e := s.BeginEffect(ctx, InstallUpdater, hash)
	if e != nil {
		t.Fatal(e)
	}
	fake := &fixtureServiceExecutor{}
	if e = s.executeService(ctx, intent.ID, p, nil, false, fake); e != nil {
		t.Fatal(e)
	}
	if fake.registers != 1 || fake.starts != 0 {
		t.Fatal("wrong effect dispatched")
	}
	if e = s.executeService(ctx, intent.ID, p, nil, false, fake); !errors.Is(e, ErrUncertain) || fake.registers != 1 {
		t.Fatal("same write replayed")
	}
	state, e := s.Inspect(ctx)
	if e != nil || !state.NativeEffects[0].Attempted || state.NativeEffects[0].Outcome != "pending" {
		t.Fatal("dispatch resolved itself", e)
	}
	root := s.root
	if s.Close() != nil {
		t.Fatal("close")
	}
	s, e = Open(ctx, root)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.executeService(ctx, intent.ID, p, nil, false, fake); !errors.Is(e, ErrUncertain) || fake.registers != 1 {
		t.Fatal("reopen authorized write replay")
	}
}
func TestConfirmedOriginalServiceIntentAllowsOnlyReadOnlyRecheck(t *testing.T) {
	ctx := context.Background()
	s, p := nativeServiceFixture(t)
	hash, _ := p.Digest()
	intent, e := s.BeginEffect(ctx, InstallUpdater, hash)
	if e != nil {
		t.Fatal(e)
	}
	fake := &fixtureServiceExecutor{}
	if e = s.executeService(ctx, intent.ID, p, nil, false, fake); e != nil {
		t.Fatal(e)
	}
	// Synthetic assertion tests the journal gate ONLY, not actual SCM evidence.
	if e = s.ResolveEffect(ctx, intent.ID, "confirmed", strings.Repeat("b", 64)); e != nil {
		t.Fatal(e)
	}
	s.mu.Lock()
	observed, e := s.serviceIntent(ctx, intent.ID, p, nil, false, false)
	s.mu.Unlock()
	if e != nil || observed.Outcome != "confirmed" {
		t.Fatal("original read-only recheck refused")
	}
	if e = s.executeService(ctx, intent.ID, p, nil, false, fake); e == nil || fake.registers != 1 {
		t.Fatal("confirmed recheck authorized another dispatch")
	}
	wrong := p
	wrong.ExecutableSHA256 = strings.Repeat("c", 64)
	s.mu.Lock()
	_, e = s.serviceIntent(ctx, intent.ID, wrong, nil, false, false)
	s.mu.Unlock()
	if e == nil {
		t.Fatal("recheck retargeted original plan")
	}
}
func TestServiceExecutorFailurePreservesPendingIntentAndRootBinding(t *testing.T) {
	ctx := context.Background()
	s, p := nativeServiceFixture(t)
	hash, _ := p.Digest()
	intent, e := s.BeginEffect(ctx, InstallUpdater, hash)
	if e != nil {
		t.Fatal(e)
	}
	fake := &fixtureServiceExecutor{err: errors.New("synthetic unknown SCM outcome")}
	wrong := p
	wrong.StateRoot += "-different"
	if e = s.executeService(ctx, intent.ID, wrong, nil, false, fake); !errors.Is(e, ErrState) || fake.registers != 0 {
		t.Fatal("root retarget admitted")
	}
	if e = s.executeService(ctx, intent.ID, p, nil, false, fake); !errors.Is(e, ErrUncertain) {
		t.Fatal("unknown SCM outcome not preserved")
	}
	if e = s.executeService(ctx, intent.ID, p, nil, false, fake); !errors.Is(e, ErrUncertain) || fake.registers != 1 {
		t.Fatal("uncertain effect retried")
	}
}
