package serviceproof

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"strings"
	"testing"
)

var fixtureEffectID = uuid.MustParse("11111111-1111-4111-8111-111111111111")

func observe(ctx context.Context, p Plan, b backend) (Observation, error) {
	return observeBound(ctx, fixtureEffectID, p, b)
}
func samplePlan() Plan {
	return Plan{Service: Agent, Executable: `C:\Program Files\CRMF\versions\0.2.0\agent.exe`, StateRoot: `C:\ProgramData\CRMF-Agent-Test`, ExecutableSHA256: strings.Repeat("a", 64), ServiceSIDType: 1}
}
func sampleSnapshot(p Plan) snapshot {
	return snapshot{Command: p.command(), Account: p.account(), Type: 16, RuntimeType: 16, Start: 3, ErrorControl: 1, SIDType: p.ServiceSIDType, State: 1}
}

type fakeReader struct {
	first, second snapshot
	calls         int
	closed        bool
	err, closeErr error
}

func (r *fakeReader) Snapshot() (snapshot, error) {
	r.calls++
	if r.calls == 1 {
		return r.first, r.err
	}
	return r.second, r.err
}
func (r *fakeReader) Close() error { r.closed = true; return r.closeErr }

type fakeBackend struct {
	reader        *fakeReader
	err, hashErr  error
	hash          string
	opens, hashes int
}

func (b *fakeBackend) Open(Service) (reader, error) { b.opens++; return b.reader, b.err }
func (b *fakeBackend) HashBinary(context.Context, string) (string, error) {
	b.hashes++
	return b.hash, b.hashErr
}
func fixture(p Plan) *fakeBackend {
	s := sampleSnapshot(p)
	return &fakeBackend{reader: &fakeReader{first: s, second: s}, hash: p.ExecutableSHA256}
}
func TestExactBootstrapPlanRejectsSecretCommandAndRedirectSelectors(t *testing.T) {
	p := samplePlan()
	if !p.Valid() {
		t.Fatal("fixture plan invalid")
	}
	paths := []string{`relative.exe`, `\\host\share\agent.exe`, `\\?\C:\agent.exe`, `C:\a\..\agent.exe`, `C:\a\agent.exe:stream`, `C:\a\agent.exe" --password=x`, `C:\a\agent.exe `, `C:\a\agent.exe.`, `C:\%TEMP%\agent.exe`, `C:\con\agent.exe`, `C:\x\COM1.exe`, `c:\agent.exe`, `C:/agent.exe`, `C:\a\arbitrary.exe`}
	for _, path := range paths {
		x := p
		x.Executable = path
		b := fixture(x)
		if _, e := observe(context.Background(), x, b); !errors.Is(e, ErrPlan) || b.opens != 0 {
			t.Fatal("invalid plan reached native reader", path)
		}
	}
	p.Service = "Spooler"
	if p.Valid() {
		t.Fatal("arbitrary service selected")
	}
	p = samplePlan()
	p.ServiceSIDType = 0
	if p.Valid() {
		t.Fatal("agent service SID not required")
	}
	p = samplePlan()
	p.Service = Updater
	p.Executable = `C:\Program Files\CRMF\updater.exe`
	p.ServiceSIDType = 0
	if !p.Valid() || !strings.Contains(p.command(), "--bootstrap-state") || p.account() != "LocalSystem" {
		t.Fatal("updater fell back to legacy mode/account")
	}
}
func TestOnlyAuthoritativeSCMAbsenceIsAnAbsenceObservation(t *testing.T) {
	p := samplePlan()
	for _, e := range []error{errors.New("access denied"), errors.New("timeout"), ErrUnconfirmed, ErrUnsupported} {
		b := fixture(p)
		b.err = e
		o, got := observe(context.Background(), p, b)
		if got == nil || o.Presence != "" || b.hashes != 0 {
			t.Fatal("error became absence", e)
		}
	}
	b := fixture(p)
	b.err = errAbsent
	o, e := observe(context.Background(), p, b)
	if e != nil || o.Presence != "absent_now" || o.ConfigurationMatches || o.BinaryMatches || o.AgentReadinessVerified || b.hashes != 0 {
		t.Fatal("scoped absence not observed", e)
	}
	if _, e = o.Digest(); e != nil {
		t.Fatal(e)
	}
}
func TestStoppedAndRunningNeverAssertActualAccountOrReadiness(t *testing.T) {
	p := samplePlan()
	for _, state := range []uint32{1, 4} {
		b := fixture(p)
		b.reader.first.State = state
		if state == 4 {
			b.reader.first.PID = 321
		}
		b.reader.second = b.reader.first
		o, e := observe(context.Background(), p, b)
		if e != nil || o.Presence != "present" || !o.ConfigurationMatches || !o.BinaryMatches || o.State != state || !b.reader.closed {
			t.Fatal("exact facts not observed", e)
		}
		if o.PublisherVerified || o.ActualAccountAccessVerified || o.AgentReadinessVerified {
			t.Fatal("SCM/admin observation was promoted to readiness")
		}
		if _, e = o.Digest(); e != nil {
			t.Fatal(e)
		}
		o.AgentReadinessVerified = true
		if _, e = o.Digest(); !errors.Is(e, ErrUnconfirmed) {
			t.Fatal("forged readiness evidence accepted")
		}
	}
}
func TestMismatchedSCMStringsNeverEscapeOrSelectAnArbitraryFile(t *testing.T) {
	p := samplePlan()
	b := fixture(p)
	secret := "synthetic-sensitive-command-output"
	b.reader.first.Command = `C:\unexpected.exe --password ` + secret
	b.reader.second = b.reader.first
	o, e := observe(context.Background(), p, b)
	if e != nil || o.ConfigurationMatches || o.BinaryMatches || b.hashes != 0 {
		t.Fatal("untrusted command selected a file", e)
	}
	raw, _ := json.Marshal(o)
	if strings.Contains(string(raw), secret) || strings.Contains(string(raw), "unexpected.exe") {
		t.Fatal("arbitrary SCM text leaked into evidence")
	}
}
func TestConfigurationMismatchesAreNotPositiveRegistrationProof(t *testing.T) {
	for _, mutate := range []func(*snapshot){func(s *snapshot) { s.Account = "root" }, func(s *snapshot) { s.RuntimeType = 48 }, func(s *snapshot) { s.Type = 32 }, func(s *snapshot) { s.Start = 2 }, func(s *snapshot) { s.ErrorControl = 0 }, func(s *snapshot) { s.Delayed = true }, func(s *snapshot) { s.Dependencies = true }, func(s *snapshot) { s.RecoveryActions = true }, func(s *snapshot) { s.SIDType = 0 }} {
		p := samplePlan()
		b := fixture(p)
		mutate(&b.reader.first)
		b.reader.second = b.reader.first
		o, e := observe(context.Background(), p, b)
		if e != nil || o.ConfigurationMatches || b.hashes != 0 {
			t.Fatal("mismatched configuration confirmed", e)
		}
	}
}
func TestRacesFileErrorsCancellationAndCloseFailureInvalidateEvidence(t *testing.T) {
	p := samplePlan()
	for _, mutate := range []func(*fakeBackend){func(b *fakeBackend) { b.reader.second.State = 2 }, func(b *fakeBackend) { b.reader.second.Command += " --extra" }, func(b *fakeBackend) { b.hashErr = errors.New("file access denied") }, func(b *fakeBackend) { b.reader.closeErr = errors.New("close failed") }, func(b *fakeBackend) { b.reader.first.State = 4; b.reader.first.PID = 0 }, func(b *fakeBackend) { b.hash = "invalid" }} {
		b := fixture(p)
		mutate(b)
		o, e := observe(context.Background(), p, b)
		if !errors.Is(e, ErrUnconfirmed) || o.Presence != "" || !b.reader.closed {
			t.Fatal("partial/racing observation accepted", e)
		}
	}
	b := fixture(p)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := observe(ctx, p, b); !errors.Is(e, ErrUnconfirmed) || b.opens != 0 {
		t.Fatal("cancelled observation accessed SCM")
	}
	b = fixture(p)
	b.hash = strings.Repeat("b", 64)
	o, e := observe(context.Background(), p, b)
	if e != nil || !o.ConfigurationMatches || o.BinaryMatches {
		t.Fatal("wrong file hash matched", e)
	}
}
func TestObservationDigestBindsExactPlanAndObservation(t *testing.T) {
	p := samplePlan()
	o, e := observe(context.Background(), p, fixture(p))
	if e != nil {
		t.Fatal(e)
	}
	d, _ := o.Digest()
	o.PID = 1
	if _, e = o.Digest(); !errors.Is(e, ErrUnconfirmed) {
		t.Fatal("stopped PID inconsistency accepted")
	}
	o.PID = 0
	o.BinaryMatches = false
	other, e := o.Digest()
	if e != nil || d == other {
		t.Fatal("digest not bound to actual observed facts")
	}
	q := p
	q.StateRoot += `-other`
	a, _ := p.Digest()
	b, _ := q.Digest()
	if a == b {
		t.Fatal("plan not bound to original destination")
	}
}
