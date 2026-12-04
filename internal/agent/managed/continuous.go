package managed

import (
	"context"
	"crypto/x509"
	"path/filepath"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/agent/deltasync"
	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/agent/transfer"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
)

type continuousSource struct {
	config   source.Config
	password []byte
}

func (s continuousSource) Clock(ctx context.Context) (string, error) {
	c, e := source.ProbeClock(ctx, s.config, s.password)
	return c.LocalDate, e
}
func (s continuousSource) Cycle(ctx context.Context, day string, after, overlap int64, limit int) (source.Cycle, error) {
	return source.ReadCycle(ctx, s.config, s.password, day, after, overlap, limit)
}
func (s continuousSource) Delta(ctx context.Context, after int64, limit int) (source.Delta, error) {
	return source.ReadDelta(ctx, s.config, s.password, after, 0, limit)
}
func (s continuousSource) DaySums(ctx context.Context, days []string) ([]source.DaySum, error) {
	return source.ReadDaySums(ctx, s.config, s.password, days)
}
func (s continuousSource) HourPage(ctx context.Context, day string, hour int, after source.HourCursor, limit int) (source.HoursPage, error) {
	return source.ReadHoursPage(ctx, s.config, s.password, day, hour, after, limit)
}

// Caller holds the installation mutex for the entire cycle. Both direct queue
// and service observation sessions use it; spool's exclusive lease also excludes
// other processes. A diagnostic cycle remains explicitly armed and separate.
func (s *Store) continuous(ctx context.Context, roots *x509.CertPool, token string, identity rawprotocol.Identity, interval time.Duration) (err error) {
	if !s.lastConfig.Valid() || !s.lastConfig.CaptureAuthorized || s.lastConfig.Identity != identity {
		return ErrState
	}
	key, pw, e := s.secrets()
	clear(key)
	if e != nil {
		return e
	}
	defer clear(pw)
	local, e := spool.Open(ctx, filepath.Join(s.root, "spool"), s.config.Source.SourceStore)
	if e != nil {
		s.syncBlocked = "spool_unavailable_or_limit"
		return privatefs.Diagnose("spool_abrir", spool.ErrState, e) // Unsafe local state requires inspection.
	}
	defer func() {
		if local.Close() != nil {
			quarantined.Store(local, true)
			s.uncertain = true
			err = ErrState
		}
	}()
	client, e := deviceclient.NewRaw(s.deviceConfig(roots), identity)
	if e != nil {
		return e
	}
	defer client.Close()
	runner := deltasync.Runner{Local: local, Target: spool.TransferTarget{Origin: s.config.Origin, Identity: identity}, Source: continuousSource{s.config.Source, pw}, Overlap: deltasync.DefaultOverlap, Timezone: s.config.Source.Timezone}
	volume := strings.ToUpper(filepath.VolumeName(filepath.Join(s.root, "spool")))
	if len(volume) == 2 && volume[0] >= 'A' && volume[0] <= 'Z' && volume[1] == ':' {
		runner.SpoolVolume = volume
	}
	runner.Send = func(ctx context.Context, id string) (spool.InlineRecord, error) {
		return transfer.SendInline(ctx, local, id, client, token)
	}
	e = runner.Run(ctx, true, interval)
	s.syncBlocked = ""
	if e != nil {
		s.syncBlocked = "delta_sync_requires_inspection"
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// Do not erase transient source/transport failures: the service records and
	// retries them. The runner has already persisted failed-cycle telemetry.
	return e
}
