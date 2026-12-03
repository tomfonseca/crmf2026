package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

var ErrDeviceIngress = errors.New("device ingress unavailable")

// Limits may be lowered explicitly, never raised above the conservative profile.
// This is a process-local admission budget, not durable proof/device throttling.
type DeviceIngressLimits struct {
	RequestsPerMinute, RequestsPerIPMinute                                    int
	Concurrent, ConcurrentPerIP                                               int
	Connections, ConnectionsPerMinute                                         int
	ReadHeaderTimeout, ReadTimeout, RequestTimeout, WriteTimeout, IdleTimeout time.Duration
}

func DefaultDeviceIngressLimits() DeviceIngressLimits {
	return DeviceIngressLimits{
		RequestsPerMinute: 600, RequestsPerIPMinute: 120, Concurrent: 4, ConcurrentPerIP: 2, Connections: 32, ConnectionsPerMinute: 240,
		ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 5 * time.Second, RequestTimeout: 6 * time.Second, WriteTimeout: 8 * time.Second, IdleTimeout: 15 * time.Second,
	}
}
func (l DeviceIngressLimits) valid() bool {
	d := DefaultDeviceIngressLimits()
	for _, pair := range [][2]int{{l.RequestsPerMinute, d.RequestsPerMinute}, {l.RequestsPerIPMinute, d.RequestsPerIPMinute}, {l.Concurrent, d.Concurrent}, {l.ConcurrentPerIP, d.ConcurrentPerIP}, {l.Connections, d.Connections}, {l.ConnectionsPerMinute, d.ConnectionsPerMinute}} {
		if pair[0] <= 0 || pair[0] > pair[1] {
			return false
		}
	}
	for _, pair := range [][2]time.Duration{{l.ReadHeaderTimeout, d.ReadHeaderTimeout}, {l.ReadTimeout, d.ReadTimeout}, {l.RequestTimeout, d.RequestTimeout}, {l.WriteTimeout, d.WriteTimeout}, {l.IdleTimeout, d.IdleTimeout}} {
		if pair[0] <= 0 || pair[0] > pair[1] {
			return false
		}
	}
	return l.RequestsPerIPMinute <= l.RequestsPerMinute && l.ConcurrentPerIP <= l.Concurrent && l.Connections >= l.Concurrent && l.ConnectionsPerMinute >= l.Connections && l.ReadHeaderTimeout <= l.ReadTimeout && l.ReadTimeout <= l.RequestTimeout && l.RequestTimeout <= l.WriteTimeout
}

type ingressCounter struct {
	epoch        int64
	used, active int
}

// DeviceIngress is a bounded explicit machine capability, not router activation.
// IPs are never retained: fixed secret-assigned slots share collisions safely.
type DeviceIngress struct {
	next    http.Handler
	trusted []netip.Prefix
	limits  DeviceIngressLimits
	maxBody int64
	started time.Time
	salt    [32]byte
	mu      sync.Mutex
	global  ingressCounter
	slots   [4096]ingressCounter
}

func NewDeviceIngress(next http.Handler, trusted []netip.Prefix, l DeviceIngressLimits) (*DeviceIngress, error) {
	return newDeviceIngress(next, trusted, l, 4096)
}

// NewDeviceInstallationIngress admits the bounded updater inventory contract;
// identity/proof handlers retain their own 4 KiB budget.
func NewDeviceInstallationIngress(next http.Handler, trusted []netip.Prefix) (*DeviceIngress, error) {
	return newDeviceIngress(next, trusted, DefaultDeviceIngressLimits(), 8192)
}

// NewDevicePipelineIngress is the outer budget for the explicitly enabled
// pipeline. Inner identity/presence handlers retain their 4 KiB body cap.
func NewDevicePipelineIngress(next http.Handler, trusted []netip.Prefix) (*DeviceIngress, error) {
	return newDeviceIngress(next, trusted, DefaultDeviceIngressLimits(), 4<<20)
}

// Only the explicit raw receiver opts into a larger, still bounded body. The
// identity/proof ingress retains its original 4 KiB cap and all deadlines.
func newDeviceIngress(next http.Handler, trusted []netip.Prefix, l DeviceIngressLimits, maxBody int64) (*DeviceIngress, error) {
	if next == nil || !l.valid() || len(trusted) > 32 || maxBody < 1 || maxBody > 4<<20 {
		return nil, ErrDeviceIngress
	}
	for _, p := range trusted {
		if !p.IsValid() || p.Bits() == 0 || p.Masked() != p || p.Addr().Is4In6() {
			return nil, ErrDeviceIngress
		}
	}
	g := &DeviceIngress{next: next, trusted: append([]netip.Prefix(nil), trusted...), limits: l, maxBody: maxBody, started: time.Now()}
	// Ephemeral admission privacy salt only, NEVER a signing key or custody fallback.
	if _, e := rand.Read(g.salt[:]); e != nil {
		return nil, ErrDeviceIngress
	}
	return g, nil
}
func (g *DeviceIngress) reserve(c *ingressCounter, rate, concurrent int) string {
	epoch := int64(time.Since(g.started) / time.Minute)
	if c.epoch != epoch {
		c.epoch = epoch
		c.used = 0
	} // active survives minute boundaries.
	if c.used >= rate {
		return "60"
	}
	c.used++
	if c.active >= concurrent {
		return "1"
	}
	c.active++
	return ""
}
func (g *DeviceIngress) release(c *ingressCounter) { g.mu.Lock(); c.active--; g.mu.Unlock() }
func (g *DeviceIngress) slot(ip netip.Addr) int {
	h := hmac.New(sha256.New, g.salt[:])
	raw := ip.As16()
	_, _ = h.Write(raw[:])
	sum := h.Sum(nil)
	return int(binary.BigEndian.Uint16(sum[:2]) & 4095)
}
func ingressDenied(w http.ResponseWriter, retry string, timeout time.Duration) {
	if timeout > time.Second {
		timeout = time.Second
	}
	controller := http.NewResponseController(w)
	_ = controller.SetReadDeadline(time.Now())
	_ = controller.SetWriteDeadline(time.Now().Add(timeout))
	w.Header().Set("Connection", "close")
	w.Header().Set("Retry-After", retry)
	problem(w, 429, "device_ingress_limited", "Aguarde antes de tentar novamente; preserve a chave original")
}
func (g *DeviceIngress) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if g == nil || g.next == nil {
		w.Header().Set("Connection", "close")
		problem(w, 503, "device_ingress_unavailable", "Ingresso de dispositivo indisponível")
		return
	}
	g.mu.Lock()
	retry := g.reserve(&g.global, g.limits.RequestsPerMinute, g.limits.Concurrent)
	g.mu.Unlock()
	if retry != "" {
		ingressDenied(w, retry, g.limits.WriteTimeout)
		return
	}
	defer g.release(&g.global)
	start := time.Now()
	controller := http.NewResponseController(w)
	if controller.SetReadDeadline(start.Add(g.limits.ReadTimeout)) != nil || controller.SetWriteDeadline(start.Add(g.limits.WriteTimeout)) != nil {
		w.Header().Set("Connection", "close")
		problem(w, 503, "device_ingress_unavailable", "Deadlines de transporte indisponíveis")
		return
	}
	ip, e := sourceIP(r, g.trusted)
	if e != nil || !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() {
		w.Header().Set("Connection", "close")
		problem(w, 400, "invalid_peer", "Origem inválida")
		return
	}
	c := &g.slots[g.slot(ip)]
	g.mu.Lock()
	retry = g.reserve(c, g.limits.RequestsPerIPMinute, g.limits.ConcurrentPerIP)
	g.mu.Unlock()
	if retry != "" {
		ingressDenied(w, retry, g.limits.WriteTimeout)
		return
	}
	defer g.release(c)
	ctx, cancel := context.WithTimeout(r.Context(), g.limits.RequestTimeout)
	defer cancel()
	r = r.WithContext(ctx)
	r.Body = http.MaxBytesReader(w, r.Body, g.maxBody)
	g.next.ServeHTTP(w, r)
}
