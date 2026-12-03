package managed

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

// CyclePlan authorizes exactly ONE first-cycle civil day, not an open-ended
// scheduler. There is intentionally no reset/rearm/replace/automatic lookback.
type CyclePlan struct {
	InstallationID uuid.UUID            `json:"installation_id"`
	ConfigSHA256   string               `json:"config_sha256"`
	Identity       rawprotocol.Identity `json:"identity"`
	Day            string               `json:"day"`
	Track          string               `json:"track"`
	Connector      string               `json:"connector"`
}

var cycleSteps = []string{"capture", "prepare", "send", "process"}

func (s *Store) cyclePath(name string) string { return filepath.Join(s.root, "cycle", name) }
func (s *Store) cyclePlan(ctx context.Context) (CyclePlan, []byte, error) {
	var p CyclePlan
	state, e := s.Status(ctx)
	if e != nil || state.Phase != "paired" {
		return p, nil, ErrState
	}
	if privatefs.Check(s.cyclePath("")) != nil {
		return p, nil, ErrState
	}
	entries, e := os.ReadDir(s.cyclePath(""))
	if e != nil || len(entries) > 9 {
		return p, nil, ErrState
	}
	allowed := map[string]bool{"plan.json": true}
	for _, step := range cycleSteps {
		allowed[step+".intent"] = true
		allowed[step+".json"] = true
	}
	for _, entry := range entries {
		if !allowed[entry.Name()] || entry.IsDir() || privatefs.Check(s.cyclePath(entry.Name())) != nil {
			return p, nil, ErrState
		}
	}
	data, e := readPrivate(s.cyclePath("plan.json"), 4096)
	if e != nil || json.Unmarshal(data, &p) != nil {
		return p, nil, ErrState
	}
	canonical, _ := json.Marshal(p)
	hash := sha256.Sum256(s.configBytes)
	day, de := time.Parse("2006-01-02", p.Day)
	if !bytes.Equal(data, canonical) || p.InstallationID != s.config.InstallationID || p.ConfigSHA256 != hex.EncodeToString(hash[:]) || p.Identity != state.Identity || de != nil || day.Year() < 2000 || day.Year() > 2100 || (p.Track != "hot" && p.Track != "cold") || p.Connector != "linxbig-sold-map-v1" {
		return p, nil, ErrState
	}
	return p, data, nil
}

// ArmCycle persists local operator authority only. No network/ERP/service effect.
func (s *Store) ArmCycle(ctx context.Context, day, track, connector string) (CyclePlan, error) {
	s.cycleMu.Lock()
	defer s.cycleMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	var zero CyclePlan
	state, e := s.status(ctx)
	if e != nil || state.Phase != "paired" {
		return zero, ErrState
	}
	d, e := time.Parse("2006-01-02", day)
	if e != nil || d.Year() < 2000 || d.Year() > 2100 || (track != "hot" && track != "cold") || connector != "linxbig-sold-map-v1" {
		return zero, ErrState
	}
	local, e := spool.Open(ctx, filepath.Join(s.root, "spool"), s.config.Source.SourceStore)
	if e != nil {
		s.uncertain = true
		return zero, ErrState
	}
	report, e := local.Inspect(ctx)
	ce := local.Close()
	if ce != nil {
		quarantined.Store(local, true)
		s.uncertain = true
	}
	if e != nil || ce != nil || len(report.Lots) != 0 || len(report.Transfers) != 0 {
		return zero, ErrState
	}
	hash := sha256.Sum256(s.configBytes)
	p := CyclePlan{InstallationID: s.config.InstallationID, ConfigSHA256: hex.EncodeToString(hash[:]), Identity: state.Identity, Day: day, Track: track, Connector: connector}
	data, e := json.Marshal(p)
	if e != nil || privatefs.Create(s.cyclePath("")) != nil {
		return zero, ErrState
	}
	if writeNew(s.cyclePath("plan.json"), data) != nil {
		return zero, ErrState
	}
	return p, nil
}

// cycleStep consumes authority durably BEFORE calling an effect. A missing or
// malformed outcome after an intent ALWAYS stops, including after reboot.
func (s *Store) cycleStep(name string, plan []byte, run func() ([]byte, error)) ([]byte, error) {
	intent := s.cyclePath(name + ".intent")
	outcome := s.cyclePath(name + ".json")
	if _, e := os.Lstat(intent); e == nil {
		original, e := readPrivate(intent, 4096)
		if e != nil || !bytes.Equal(original, plan) {
			return nil, ErrState
		}
		data, e := readPrivate(outcome, 16384)
		if e != nil {
			return nil, ErrState
		}
		return data, nil
	} else if !os.IsNotExist(e) {
		return nil, ErrState
	}
	if _, e := os.Lstat(outcome); !os.IsNotExist(e) {
		return nil, ErrState
	}
	if writeNew(intent, plan) != nil {
		return nil, ErrState
	}
	data, e := run()
	if e != nil || len(data) > 16384 || !json.Valid(data) {
		return nil, ErrState
	}
	if writeNew(outcome, data) != nil {
		return nil, ErrState
	}
	return data, nil
}

func (s *Store) cycleProcessing(ctx context.Context, record spool.TransferRecord, roots *x509.CertPool, write bool) (rawprotocol.Processing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var zero rawprotocol.Processing
	token, identity, e := s.access(ctx, roots)
	if e != nil || record.State != "raw_received" || record.Target.Identity != identity || record.Target.Origin != s.config.Origin {
		return zero, ErrState
	}
	api, e := deviceclient.NewRaw(deviceclient.Config{Origin: s.config.Origin, RootCAs: roots}, identity)
	if e != nil {
		return zero, ErrState
	}
	defer api.Close()
	result, e := api.Processing(ctx, token, record.BatchID, write)
	if e != nil || result.Receipt.RequestID != record.RequestID || result.Receipt.Announcement != record.Announcement {
		return zero, ErrState
	}
	return result, nil
}

// CycleOnce resumes only positively checkpointed stages. It never recaptures,
// retransmits or repeats SQL after uncertainty; exact bytes and UUIDs survive.
func (s *Store) CycleOnce(ctx context.Context, roots *x509.CertPool) (rawprotocol.Processing, error) {
	s.cycleMu.Lock()
	defer s.cycleMu.Unlock()
	var zero rawprotocol.Processing
	p, plan, e := s.cyclePlan(ctx)
	if e != nil {
		return zero, e
	}
	data, e := s.cycleStep("capture", plan, func() ([]byte, error) {
		clock, e := s.SourceClock(ctx, roots)
		if e != nil || p.Day > clock.LocalDate {
			return nil, ErrState
		}
		receipt, e := s.captureAuthorized(ctx, p.Day, p.Track, p.Connector, roots)
		if e != nil {
			return nil, e
		}
		return json.Marshal(receipt)
	})
	if e != nil {
		return zero, e
	}
	var receipt spool.Receipt
	if json.Unmarshal(data, &receipt) != nil || receipt.ID == "" {
		return zero, ErrState
	}
	_, e = s.cycleStep("prepare", plan, func() ([]byte, error) {
		r, e := s.Transfer(ctx, receipt.ID, "prepare", p.Track, p.Connector, roots)
		if e != nil {
			return nil, e
		}
		return json.Marshal(r)
	})
	if e != nil {
		return zero, e
	}
	data, e = s.cycleStep("send", plan, func() ([]byte, error) {
		r, e := s.Transfer(ctx, receipt.ID, "send", "", "", roots)
		if e != nil {
			return nil, e
		}
		return json.Marshal(r)
	})
	if e != nil {
		return zero, e
	}
	var record spool.TransferRecord
	if json.Unmarshal(data, &record) != nil || record.LocalID != receipt.ID || record.Target.Identity != p.Identity || record.Announcement.WindowFrom != p.Day || record.Announcement.Track != p.Track || record.Announcement.ConnectorVersion != p.Connector {
		return zero, ErrState
	}
	data, e = s.cycleStep("process", plan, func() ([]byte, error) {
		r, e := s.cycleProcessing(ctx, record, roots, true)
		if e != nil {
			return nil, e
		}
		return json.Marshal(r)
	})
	if e != nil {
		return zero, e
	}
	result, e := rawprotocol.DecodeProcessing(data)
	if e != nil || !result.Processed || result.Receipt.Identity != p.Identity || result.Receipt.BatchID != record.BatchID || result.Receipt.Announcement != record.Announcement {
		return zero, ErrState
	}
	return result, nil
}

// InspectCycleProcessing is read-only recovery; it does not resolve/rewrite a
// consumed local intent, trigger processing, or authorize the next capture.
func (s *Store) InspectCycleProcessing(ctx context.Context, roots *x509.CertPool) (rawprotocol.Processing, error) {
	s.cycleMu.Lock()
	defer s.cycleMu.Unlock()
	_, _, e := s.cyclePlan(ctx)
	if e != nil {
		return rawprotocol.Processing{}, e
	}
	data, e := readPrivate(s.cyclePath("send.json"), 16384)
	if e != nil {
		return rawprotocol.Processing{}, e
	}
	var r spool.TransferRecord
	if json.Unmarshal(data, &r) != nil {
		return rawprotocol.Processing{}, ErrState
	}
	return s.cycleProcessing(ctx, r, roots, false)
}

// Unarmed installations retain their prepared-only queue behavior.
func (s *Store) hasCycle() (bool, error) {
	_, e := os.Lstat(s.cyclePath(""))
	if os.IsNotExist(e) {
		return false, nil
	}
	if e != nil {
		return false, ErrState
	}
	return true, nil
}
