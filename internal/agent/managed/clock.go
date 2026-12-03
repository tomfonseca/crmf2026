package managed

import (
	"context"
	"crypto/x509"

	"github.com/crmf/crmf/internal/agent/source"
)

// SourceClock is an EXPLICIT assisted observation. Original device proof must
// succeed before any source I/O; no enrollment, credential or endpoint fallback.
// An explicitly armed first cycle also invokes it before capture. The probe
// itself never creates a lot/cursor/window or asserts heartbeat health.
func (s *Store) SourceClock(ctx context.Context, roots *x509.CertPool) (source.ClockObservation, error) {
	return s.sourceClock(ctx, roots, source.ProbeClock)
}
func (s *Store) sourceClock(ctx context.Context, roots *x509.CertPool, probe func(context.Context, source.Config, []byte) (source.ClockObservation, error)) (source.ClockObservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, _, e := s.access(ctx, roots); e != nil {
		return source.ClockObservation{}, ErrState
	}
	key, password, e := s.secrets()
	clear(key)
	if e != nil {
		clear(password)
		return source.ClockObservation{}, ErrState
	}
	defer clear(password)
	observation, e := probe(ctx, s.config.Source, password)
	if e != nil {
		return source.ClockObservation{}, ErrState
	}
	return observation, nil
}
