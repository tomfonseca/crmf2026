package managed

import (
	"crypto/x509"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"time"
)

type cachedAccess struct {
	token    string
	identity rawprotocol.Identity
	origin   string
	expiry   time.Time
}

func (s *Store) invalidateAccess() {
	s.tokenMu.Lock()
	s.accessCache = cachedAccess{}
	s.tokenMu.Unlock()
}
func (s *Store) deviceConfig(roots *x509.CertPool) deviceclient.Config {
	return deviceclient.Config{Origin: s.config.Origin, RootCAs: roots, OnUnauthorized: s.invalidateAccess}
}
