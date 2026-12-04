package deltasync

import (
	"context"
	"fmt"
	"time"

	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/storetime"
)

// Observe successful existing reads only; telemetry never adds ERP queries.
type observedSource struct {
	Source
	now     func() time.Time
	summary *agentcontrol.SyncTelemetry
	readAt  string // Only reads in this cycle, never the previous persisted sample.
}

func (s *observedSource) read(err error) {
	if err == nil {
		s.readAt = s.now().UTC().Format(time.RFC3339)
		s.summary.ERPLastReadAt = s.readAt
	}
}
func (s *observedSource) Clock(ctx context.Context) (string, error) {
	v, e := s.Source.Clock(ctx)
	s.read(e)
	return v, e
}
func (s *observedSource) Cycle(ctx context.Context, day string, a, o int64, n int) (source.Cycle, error) {
	v, e := s.Source.Cycle(ctx, day, a, o, n)
	s.read(e)
	return v, e
}
func (s *observedSource) Delta(ctx context.Context, a int64, n int) (source.Delta, error) {
	v, e := s.Source.Delta(ctx, a, n)
	s.read(e)
	return v, e
}
func (s *observedSource) DaySums(ctx context.Context, days []string) ([]source.DaySum, error) {
	v, e := s.Source.DaySums(ctx, days)
	s.read(e)
	return v, e
}
func (s *observedSource) HourPage(ctx context.Context, day string, h int, c source.HourCursor, n int) (source.HoursPage, error) {
	v, e := s.Source.HourPage(ctx, day, h, c, n)
	s.read(e)
	return v, e
}
func setHourCheck(s *agentcontrol.SyncTelemetry, zone, day string, hour int, state string) {
	p, e := storetime.New(zone)
	if e != nil {
		return
	}
	stamp, e := p.Resolve(fmt.Sprintf("%s %02d:00:00", day, hour))
	if e != nil {
		return
	}
	s.HourCheck = &agentcontrol.HourCheck{State: state, Hour: stamp.UTC.Format(time.RFC3339)}
}
