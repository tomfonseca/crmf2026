package main

import (
	"context"
	"crypto/x509"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

type fakeSetupStore struct {
	phase              string
	pairErr, recoverEr error
	paired, recovered  bool
	closed             bool
}

func (s *fakeSetupStore) Status(context.Context) (managed.Status, error) {
	return managed.Status{Phase: s.phase}, nil
}
func (s *fakeSetupStore) Pair(_ context.Context, code string, _ *x509.CertPool) (managed.Status, error) {
	if code != "K7QX29MD" {
		return managed.Status{}, errors.New("unexpected code")
	}
	s.paired = true
	if s.pairErr != nil {
		return managed.Status{}, s.pairErr
	}
	s.phase = "paired"
	return managed.Status{Phase: "paired"}, nil
}
func (s *fakeSetupStore) RecoverPair(context.Context, *x509.CertPool) (managed.Status, error) {
	s.recovered = true
	if s.recoverEr != nil {
		return managed.Status{}, s.recoverEr
	}
	s.phase = "paired"
	return managed.Status{Phase: "paired"}, nil
}
func (s *fakeSetupStore) Close() error { s.closed = true; return nil }

type setupFixture struct {
	ops         setupOps
	store       *fakeSetupStore
	exists      bool
	running     bool
	created     *managed.Profile
	started     bool
	marked      bool
	diagnoseErr error
	preErr      error
	createErr   error
	startErr    error
	diagnosed   source.Config
	logs        bool
}

func newSetupFixture() *setupFixture {
	f := &setupFixture{store: &fakeSetupStore{phase: "initialized"}}
	now := time.Now().UTC()
	dest := installprotocol.Destination{Protocol: installprotocol.PreflightProtocol, Identity: rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}, NetworkName: "Farmácias Silva", StoreName: "Loja Centro", DeviceName: "Caixa 1", ERP: "linx_big", Timezone: "America/Sao_Paulo", SourceStore: 4, HotInterval: 5400, ServerTime: now, ExpiresAt: now.Add(time.Hour)}
	f.ops = setupOps{
		prevalidate: func(_ context.Context, origin, code string) (installprotocol.Destination, error) {
			if origin != "https://central.example" || code != "K7QX29MD" {
				return installprotocol.Destination{}, errors.New("unexpected prevalidation")
			}
			return dest, f.preErr
		},
		diagnose: func(_ context.Context, c source.Config, pw []byte) (source.Report, error) {
			f.diagnosed = c
			if string(pw) != `se"nha 1` {
				return source.Report{}, source.ErrConnection
			}
			return source.Report{}, f.diagnoseErr
		},
		create: func(_ context.Context, root string, p managed.Profile, pw []byte) (setupStore, error) {
			if f.createErr != nil {
				return nil, f.createErr
			}
			f.created = &p
			f.exists = true
			return f.store, nil
		},
		open:           func(context.Context, string) (setupStore, error) { return f.store, nil },
		exists:         func(string) (bool, error) { return f.exists, nil },
		serviceRunning: func() (bool, error) { return f.running, nil },
		startService:   func(context.Context) error { f.started = true; return f.startErr },
		markConfigured: func(string, string) error { f.marked = true; return nil },
		prepareLogs:    func(string) error { f.logs = true; return nil },
		progress:       func(string) {},
	}
	return f
}

func baseRequest() setupRequest {
	return setupRequest{Root: "/state", Origin: "https://central.example", Code: "k7qx-29md", Password: []byte(`se"nha 1`), Port: 3306, User: "crmf_leitura"}
}

func TestSetupFreshInstallation(t *testing.T) {
	f := newSetupFixture()
	r := performSetup(context.Background(), baseRequest(), f.ops)
	if !r.OK || r.Store != "Loja Centro" || r.Network != "Farmácias Silva" {
		t.Fatalf("unexpected result %+v", r)
	}
	if f.created == nil || f.created.ExpectedDeviceID == nil || f.created.Source.SourceStore != 4 || f.created.Source.Host != "127.0.0.1" || f.created.Source.Database != "gerente" || f.created.IntervalSeconds != 5400 || f.created.Origin != "https://central.example" {
		t.Fatalf("profile not derived from destination: %+v", f.created)
	}
	if !f.store.paired || !f.store.closed || !f.started || !f.marked || !f.logs {
		t.Fatalf("missing step: %+v started=%v marked=%v", f.store, f.started, f.marked)
	}
}

func TestSetupRejectsBadCodeBeforeNetwork(t *testing.T) {
	f := newSetupFixture()
	req := baseRequest()
	req.Code = "1234"
	f.ops.prevalidate = func(context.Context, string, string) (installprotocol.Destination, error) {
		t.Fatal("must not contact the central")
		return installprotocol.Destination{}, nil
	}
	if r := performSetup(context.Background(), req, f.ops); r.OK || r.Step != "codigo" {
		t.Fatalf("unexpected result %+v", r)
	}
}

func TestSetupStopsBeforeStateWhenERPFails(t *testing.T) {
	f := newSetupFixture()
	req := baseRequest()
	req.Password = []byte("errada")
	r := performSetup(context.Background(), req, f.ops)
	if r.OK || r.Step != "erp" || !strings.Contains(r.Message, "senha") || f.created != nil {
		t.Fatalf("unexpected result %+v created=%v", r, f.created)
	}
	if strings.Contains(r.Message, "errada") {
		t.Fatal("password leaked into result")
	}
}

func TestSetupCentralUnavailable(t *testing.T) {
	f := newSetupFixture()
	f.preErr = errors.New("offline")
	if r := performSetup(context.Background(), baseRequest(), f.ops); r.OK || r.Step != "central" || f.created != nil {
		t.Fatalf("unexpected result %+v", r)
	}
}

func TestSetupPrevalidationFailuresRemainDistinctAndDoNotWriteState(t *testing.T) {
	for _, tt := range []struct {
		err           error
		step, message string
	}{
		{deviceclient.ErrInstallationCodeRejected, "codigo", "Código recusado"},
		{deviceclient.ErrInstallationStoreUnavailable, "loja", "Loja indisponível"},
		{deviceclient.ErrInstallationPlanUnavailable, "plano", "Plano indisponível"},
		{deviceclient.ErrInstallationAttemptsLimited, "tentativas", "Limite de tentativas"},
		{deviceclient.ErrUnavailable, "central", "Central indisponível"},
	} {
		t.Run(tt.step, func(t *testing.T) {
			f := newSetupFixture()
			f.preErr = tt.err
			r := performSetup(context.Background(), baseRequest(), f.ops)
			if r.OK || r.Step != tt.step || !strings.Contains(r.Message, tt.message) || f.created != nil || f.started || f.marked {
				t.Fatalf("unexpected setup result: %+v", r)
			}
		})
	}
}

func TestSetupPairFailureThenRetryRecovers(t *testing.T) {
	f := newSetupFixture()
	f.store.pairErr = errors.New("lost response")
	f.store.phase = "initialized"
	r := performSetup(context.Background(), baseRequest(), f.ops)
	if r.OK || r.Step != "pareamento" || f.started {
		t.Fatalf("unexpected first result %+v", r)
	}
	// The real store moves to pair_attempted before calling the central.
	f.store.phase = "pair_attempted"
	r = performSetup(context.Background(), baseRequest(), f.ops)
	if !r.OK || !f.store.recovered || !f.started {
		t.Fatalf("retry did not recover: %+v", r)
	}
}

func TestSetupExistingPairedOnlyStartsService(t *testing.T) {
	f := newSetupFixture()
	f.exists = true
	f.store.phase = "paired"
	req := baseRequest()
	req.Code, req.Password = "", nil
	r := performSetup(context.Background(), req, f.ops)
	if !r.OK || f.store.paired || !f.started || f.created != nil || !f.logs {
		t.Fatalf("unexpected result %+v", r)
	}
}

func TestSetupAlreadyRunningIsNoop(t *testing.T) {
	f := newSetupFixture()
	f.running = true
	f.ops.exists = func(string) (bool, error) { t.Fatal("must not touch state"); return false, nil }
	if r := performSetup(context.Background(), baseRequest(), f.ops); !r.OK || f.started {
		t.Fatalf("unexpected result %+v", r)
	}
}

func TestSetupServiceFailureIsReported(t *testing.T) {
	f := newSetupFixture()
	f.startErr = errors.New("stopped")
	if r := performSetup(context.Background(), baseRequest(), f.ops); r.OK || r.Step != "servico" || f.marked {
		t.Fatalf("unexpected result %+v", r)
	}
}

func TestSplitRawPasswordKeepsQuotesAndSpaces(t *testing.T) {
	raw := `"C:\Program Files\CRMF\agent.exe" setup --state "C:\ProgramData\CRMF" --code K7QX29MD --password-raw=a "b" c `
	args := []string{"--state", `C:\ProgramData\CRMF`, "--code", "K7QX29MD", "--password-raw=a", "b", "c"}
	rest, pw, ok := splitRawPassword(args, raw)
	if !ok || string(pw) != `a "b" c ` || len(rest) != 4 {
		t.Fatalf("got %q %q %v", rest, pw, ok)
	}
	if _, _, ok := splitRawPassword([]string{"--state", "x"}, raw); ok {
		t.Fatal("marker absent must not be detected")
	}
}

func TestNormalizePairCode(t *testing.T) {
	if got := normalizePairCode(" k7qx-29md "); got != "K7QX29MD" {
		t.Fatalf("got %q", got)
	}
}
