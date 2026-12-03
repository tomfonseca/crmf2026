//go:build windows

package managed

import (
	"github.com/google/uuid"
	"testing"
	"time"
)

func TestNativeAccessCacheReuseExpiryAnd401(t *testing.T) {
	s, o, p := sessionFixture(t)
	defer o.Close()
	access := func() string {
		t.Helper()
		s.mu.Lock()
		defer s.mu.Unlock()
		token, identity, e := s.access(t.Context(), o.roots)
		if e != nil || identity != p.identity {
			t.Fatal("access", e)
		}
		return token
	}
	first := access()
	if second := access(); second != first {
		t.Fatal("token not reused")
	}
	p.mu.Lock()
	count := p.auth
	p.mu.Unlock()
	if count != 1 {
		t.Fatal("repeated proof", count)
	}
	s.tokenMu.Lock()
	s.accessCache.expiry = time.Now().Add(5 * time.Second)
	s.tokenMu.Unlock()
	second := access()
	if second == first {
		t.Fatal("near-expiry token reused")
	}
	p.mu.Lock()
	p.deny = true
	p.mu.Unlock()
	// A denied operation invalidates credentials, but never replays a write.
	if _, e := s.Configuration(t.Context(), o.roots); e == nil {
		t.Fatal("denial accepted")
	}
	third := access()
	if third == second {
		t.Fatal("401 token reused")
	}
	s.tokenMu.Lock()
	s.accessCache.identity.DeviceID = uuid.New()
	s.tokenMu.Unlock()
	fourth := access()
	if fourth == third {
		t.Fatal("foreign identity cache reused")
	}
	s.tokenMu.Lock()
	s.accessCache.expiry = time.Time{}
	s.tokenMu.Unlock()
	before := access()
	if before == fourth {
		t.Fatal("missing expiration cached")
	}
	s.invalidateAccess()
	s.tokenMu.Lock()
	empty := s.accessCache == cachedAccess{}
	s.tokenMu.Unlock()
	if !empty {
		t.Fatal("cache invalidation failed")
	}
}
