package setupstage

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"

	"github.com/crmf/crmf/internal/setupbundle"
	"github.com/crmf/crmf/internal/setuppublisher"
)

// ErrNoOriginal is ONLY an authoritative absence of the permanent admission.
// It is not proof that services, another installer or an ERP writer are absent.
var ErrNoOriginal = errors.New("original loader admission absent now")
var errEvidenceAbsent = errors.New("original evidence file absent now")

type admissionDocument struct {
	Schema  int                `json:"schema_version"`
	Attempt string             `json:"attempt_directory"`
	Bundle  setupbundle.Report `json:"bundle"`
}
type sealedDocument struct {
	Schema int                `json:"schema_version"`
	Bundle setupbundle.Report `json:"bundle"`
}

func decodeAdmission(body []byte, report setupbundle.Report) (admissionDocument, error) {
	var d admissionDocument
	if len(body) == 0 || len(body) > 4096 || json.Unmarshal(body, &d) != nil || d.Schema != 1 || d.Bundle != report || !bytes.Equal(body, document(d)) {
		return admissionDocument{}, ErrStage
	}
	const prefix = "CRMF-Loader-Stage-"
	suffix := strings.TrimPrefix(d.Attempt, prefix)
	if suffix == d.Attempt || len(suffix) != 32 || strings.ToLower(suffix) != suffix {
		return admissionDocument{}, ErrStage
	}
	if _, err := hex.DecodeString(suffix); err != nil {
		return admissionDocument{}, ErrStage
	}
	return d, nil
}

type recoveryStore interface {
	store
	readEvidence(string) ([]byte, error) // immutable guards; authoritative file absence only
}
type recoveryFactory func(setupbundle.Report) (recoveryStore, error)

// RecoverPrepared continues ONLY the original sealed, never-dispatched handoff.
// Requires an exclusive native attempt lock spanning inspection through Run/exit.
// A consumed/partial handoff is NEVER retried, even with a zero exit record.
// No reset, extraction, file repair, identity recovery or new admission is done.
func RecoverPrepared(ctx context.Context, source fs.FS, pins []setupbundle.Entry) (*Lease, error) {
	admission, err := setuppublisher.AdmitSelf(ctx)
	if err != nil {
		return nil, ErrStage
	}
	lease, err := recoverPrepared(ctx, source, pins, func(report setupbundle.Report) (recoveryStore, error) { return nativeRecoverPrepared(report) })
	if err != nil {
		if admission.Close() != nil {
			uncertain.Store(admission, admission)
			return nil, ErrStage
		}
		return nil, err
	}
	lease.store = &admittedStore{store: lease.store, admission: admission}
	return lease, nil
}
func recoverPrepared(ctx context.Context, source fs.FS, pins []setupbundle.Entry, begin recoveryFactory) (*Lease, error) {
	if ctx == nil || ctx.Err() != nil || begin == nil {
		return nil, ErrStage
	}
	pins = append([]setupbundle.Entry(nil), pins...)
	report, err := setupbundle.Verify(source, pins)
	if err != nil || !canonicalConfig(pins) || ctx.Err() != nil {
		return nil, ErrStage
	}
	staged, err := begin(report)
	if err != nil || staged == nil {
		if staged != nil {
			if staged.close() != nil {
				uncertain.Store(staged, staged)
				return nil, ErrStage
			}
		} else if err == ErrNoOriginal {
			return nil, ErrNoOriginal
		}
		return nil, ErrStage
	}
	ok := false
	defer func() {
		if !ok {
			if staged.close() != nil {
				uncertain.Store(staged, staged)
			}
		}
	}()
	for _, name := range []string{"stage-intent.json", "stage-sealed.json"} {
		body, err := staged.readEvidence(name)
		if err != nil || !bytes.Equal(body, document(sealedDocument{1, report})) {
			return nil, ErrStage
		}
	}
	for _, name := range []string{"handoff-intent.json", "handoff-result.json"} {
		if _, err := staged.readEvidence(name); err != errEvidenceAbsent {
			return nil, ErrStage
		}
	}
	if ctx.Err() != nil || staged.seal(pins) != nil || ctx.Err() != nil {
		return nil, ErrStage
	}
	ok = true
	return &Lease{&leaseState{store: staged, done: make(chan struct{})}}, nil
}
func canonicalConfig(pins []setupbundle.Entry) bool {
	for _, pin := range pins {
		if pin.Name == setupbundle.Names()[1] && pin.Size == 273 && pin.SHA256 == configHash {
			return true
		}
	}
	return false
}
