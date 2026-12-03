package setupstage

import (
	"bytes"
	"context"
	"testing"

	"github.com/crmf/crmf/internal/setupbundle"
)

type recoveryFixture struct {
	*fakeStore
	readFailure  string
	closeFailure bool
}

func (s *recoveryFixture) readEvidence(name string) ([]byte, error) {
	if s.readFailure == name {
		return nil, ErrStage
	}
	body, exists := s.files[name]
	if !exists {
		return nil, errEvidenceAbsent
	}
	return bytes.Clone(body), nil
}
func (s *recoveryFixture) close() error {
	s.closes++
	if s.closeFailure {
		return ErrStage
	}
	return nil
}
func recoverable(t *testing.T) *recoveryFixture {
	t.Helper()
	s := fake()
	l := ready(t, s)
	if l.Close() != nil {
		t.Fatal("fixture close")
	}
	s.closes = 0
	s.events = nil
	return &recoveryFixture{fakeStore: s}
}
func recoverFixture(t *testing.T, s *recoveryFixture) (*Lease, error) {
	t.Helper()
	source, pins := payloadFixture()
	return recoverPrepared(context.Background(), source, pins, func(setupbundle.Report) (recoveryStore, error) { return s, nil })
}
func TestRecoverPreparedNeverExtractsAndDispatchesOriginalOnce(t *testing.T) {
	s := recoverable(t)
	writes := s.writes
	s.process = exited()
	l, err := recoverFixture(t, s)
	if err != nil || l == nil || s.writes != writes || s.starts != 0 || len(s.events) != 1 || s.events[0] != "seal" {
		t.Fatal("recovery wrote/extracted/launched")
	}
	copyLease := *l
	if l.Run(context.Background()) != nil || copyLease.Run(context.Background()) != ErrStage || s.starts != 1 || s.writes != writes {
		t.Fatal("original handoff not single use")
	}
	if l.Close() != nil || s.closes != 1 {
		t.Fatal("recovered guards not closed")
	}
}
func TestRecoverPreparedRejectsConsumedEvenWithRecordedZeroExit(t *testing.T) {
	for _, record := range []string{"handoff-intent.json", "handoff-result.json"} {
		t.Run(record, func(t *testing.T) {
			s := recoverable(t)
			s.files[record] = []byte("{\"schema_version\":1}\n")
			l, err := recoverFixture(t, s)
			if err != ErrStage || l != nil || s.starts != 0 || s.closes != 1 {
				t.Fatal("consumed handoff recovered")
			}
		})
	}
}
func TestRecoverPreparedRejectsMissingPartialExtraAndReorderedEvidence(t *testing.T) {
	for _, name := range []string{"stage-intent.json", "stage-sealed.json"} {
		for _, variant := range []string{"missing", "partial", "extra", "newline"} {
			t.Run(name+variant, func(t *testing.T) {
				s := recoverable(t)
				switch variant {
				case "missing":
					delete(s.files, name)
				case "partial":
					s.files[name] = []byte("{")
				case "extra":
					s.files[name] = append([]byte(" "), s.files[name]...)
				case "newline":
					s.files[name] = bytes.TrimSpace(s.files[name])
				}
				l, err := recoverFixture(t, s)
				if err != ErrStage || l != nil || s.starts != 0 {
					t.Fatal("incomplete evidence recovered")
				}
			})
		}
	}
}
func TestRecoverDoesNotConvertUnknownReadToAbsent(t *testing.T) {
	for _, name := range []string{"stage-intent.json", "stage-sealed.json", "handoff-intent.json", "handoff-result.json"} {
		t.Run(name, func(t *testing.T) {
			s := recoverable(t)
			s.readFailure = name
			l, err := recoverFixture(t, s)
			if err != ErrStage || l != nil {
				t.Fatal("read uncertainty ignored")
			}
		})
	}
}
func TestRecoverFactoryAbsenceOnlyAndCloseFailure(t *testing.T) {
	source, pins := payloadFixture()
	for _, failure := range []error{ErrStage, ErrNoOriginal} {
		l, err := recoverPrepared(context.Background(), source, pins, func(setupbundle.Report) (recoveryStore, error) { return nil, failure })
		if l != nil || err != failure {
			t.Fatal("factory absence conflated")
		}
	}
	s := recoverable(t)
	s.closeFailure = true
	l, err := recoverPrepared(context.Background(), source, pins, func(setupbundle.Report) (recoveryStore, error) { return s, ErrNoOriginal })
	if l != nil || err != ErrStage {
		t.Fatal("partial factory/close error promoted to absence")
	}
}
func TestRecoverCannotRetargetAdmission(t *testing.T) {
	source, pins := payloadFixture()
	report, err := setupbundle.Verify(source, pins)
	if err != nil {
		t.Fatal(err)
	}
	d := admissionDocument{1, "CRMF-Loader-Stage-0123456789abcdef0123456789abcdef", report}
	good := document(d)
	if _, err := decodeAdmission(good, report); err != nil {
		t.Fatal("valid original")
	}
	for _, name := range []string{"CRMF-Loader-Stage-../relative", "CRMF-Loader-Stage-0123456789ABCDEF0123456789abcdef", "CRMF-Retired-0123456789abcdef0123456789abcdef", "CRMF-Loader-Stage-0123456789abcdef0123456789abcdeg"} {
		d.Attempt = name
		if _, err := decodeAdmission(document(d), report); err != ErrStage {
			t.Fatal("attempt retarget admitted")
		}
	}
	for _, body := range [][]byte{bytes.TrimSpace(good), append([]byte(" "), good...), bytes.Replace(good, []byte("\"schema_version\":1"), []byte("\"schema_version\":1,\"schema_version\":1"), 1), bytes.Replace(good, []byte("\"schema_version\":1"), []byte("\"schema_version\":1,\"unknown\":true"), 1)} {
		if _, err := decodeAdmission(body, report); err != ErrStage {
			t.Fatal("noncanonical admission admitted")
		}
	}
	report.Bytes++
	if _, err := decodeAdmission(good, report); err != ErrStage {
		t.Fatal("bundle retarget admitted")
	}
}
func TestRecoverUnconfiguredPublisherRejectsBeforeFS(t *testing.T) {
	l, err := RecoverPrepared(context.Background(), nil, nil)
	if err != ErrStage || l != nil {
		t.Fatal("missing pin admitted")
	}
}
func TestCloseFailureDoesNotBecomeSuccessOnSecondClose(t *testing.T) {
	s := fake()
	s.process = exited()
	admission := &fakeAdmission{failure: ErrStage}
	source, pins := payloadFixture()
	l, err := prepare(context.Background(), source, pins, func(setupbundle.Report) (store, error) { return &admittedStore{store: s, admission: admission}, nil })
	if err != nil || l.Run(context.Background()) != ErrStage {
		t.Fatal("fixture")
	}
	if l.Close() != ErrStage || l.Close() != ErrStage || admission.closes != 1 {
		t.Fatal("close uncertainty erased or retried")
	}
}
