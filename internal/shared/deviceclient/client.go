// Package deviceclient constructs a private, origin-bound HTTPS client for the
// five device authentication/state operations. No defaults in cmd/agent/server.
package deviceclient

import (
	"context"
	"crypto/x509"
	"errors"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
)

var ErrUnavailable = errors.New("device HTTPS request unavailable; preserve original state and inspect before retry")
var ErrConfig = errors.New("device HTTPS configuration unavailable")

type Limits struct {
	RequestTimeout, DialTimeout, TLSHandshakeTimeout, HeaderTimeout time.Duration
	MaxResponseBytes, MaxHeaderBytes                                int64
	MaxConcurrent                                                   int
}

func DefaultLimits() Limits {
	return Limits{5 * time.Second, 2 * time.Second, 2 * time.Second, 2 * time.Second, 8192, 8192, 4}
}

type Config struct {
	Origin  string
	RootCAs *x509.CertPool
	Limits  Limits
	// OnUnauthorized invalidates caller-owned memory credentials; it must not reenter this client.
	OnUnauthorized func()
}
type Client struct {
	api  *ingestcontract.ClientWithResponses
	wire *wire
}

// New does not contact the network. Nil roots select OS trust, never insecure
// fallback; supplied public roots are cloned. Limits may only be reduced.
func New(c Config) (*Client, error) {
	origin, e := url.Parse(c.Origin)
	if e != nil || !validOrigin(origin, c.Origin) {
		return nil, ErrConfig
	}
	limits := c.Limits
	if limits == (Limits{}) {
		limits = DefaultLimits()
	}
	if !validLimits(limits) {
		return nil, ErrConfig
	}
	var roots *x509.CertPool
	if c.RootCAs != nil {
		if c.RootCAs.Equal(x509.NewCertPool()) {
			return nil, ErrConfig
		}
		roots = c.RootCAs.Clone()
	} else {
		roots, e = x509.SystemCertPool()
		if e != nil || roots == nil {
			return nil, ErrConfig
		}
	}
	w := newWire(origin.Host, roots, limits)
	w.onUnauthorized = c.OnUnauthorized
	api, e := ingestcontract.NewClientWithResponses(c.Origin, ingestcontract.WithHTTPClient(w))
	if e != nil {
		w.close()
		return nil, ErrConfig
	}
	return &Client{api, w}, nil
}
func validLimits(l Limits) bool {
	d := DefaultLimits()
	return l.RequestTimeout > 0 && l.RequestTimeout <= d.RequestTimeout && l.DialTimeout > 0 && l.DialTimeout <= d.DialTimeout && l.DialTimeout <= l.RequestTimeout && l.TLSHandshakeTimeout > 0 && l.TLSHandshakeTimeout <= d.TLSHandshakeTimeout && l.TLSHandshakeTimeout <= l.RequestTimeout && l.HeaderTimeout > 0 && l.HeaderTimeout <= d.HeaderTimeout && l.HeaderTimeout <= l.RequestTimeout && l.MaxResponseBytes > 0 && l.MaxResponseBytes <= d.MaxResponseBytes && l.MaxHeaderBytes > 0 && l.MaxHeaderBytes <= d.MaxHeaderBytes && l.MaxConcurrent > 0 && l.MaxConcurrent <= d.MaxConcurrent
}
func validOrigin(u *url.URL, raw string) bool {
	if u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.Host == "" || u.Path != "" || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" || u.String() != raw || strings.ContainsAny(raw, "\\%#?\r\n\t ") {
		return false
	}
	host := u.Hostname()
	if port := u.Port(); port != "" {
		n, e := strconv.Atoi(port)
		if e != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return false
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return false
	}
	if a, e := netip.ParseAddr(host); e == nil {
		return a.Zone() == "" && !a.Is4In6() && a.String() == host
	}
	if len(host) > 253 || host != strings.ToLower(host) || strings.HasSuffix(host, ".") {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	return true
}

// Close is idempotent, cancels active requests and refuses new operations.
func (c *Client) Close() {
	if c != nil && c.wire != nil {
		c.wire.close()
	}
}
func invoke[T any](c *Client, n int, fn func() (*T, error)) (*T, error) {
	if c == nil || c.api == nil || n != 0 {
		return nil, ErrUnavailable
	}
	r, e := fn()
	if e != nil {
		return nil, ErrUnavailable
	}
	return r, nil
}
func (c *Client) ChallengeDeviceWithResponse(ctx context.Context, b ingestcontract.ChallengeDeviceJSONRequestBody, ed ...ingestcontract.RequestEditorFn) (*ingestcontract.ChallengeDeviceResponse, error) {
	return invoke(c, len(ed), func() (*ingestcontract.ChallengeDeviceResponse, error) {
		return c.api.ChallengeDeviceWithResponse(ctx, b)
	})
}
func (c *Client) PairDeviceWithResponse(ctx context.Context, b ingestcontract.PairDeviceJSONRequestBody, ed ...ingestcontract.RequestEditorFn) (*ingestcontract.PairDeviceResponse, error) {
	return invoke(c, len(ed), func() (*ingestcontract.PairDeviceResponse, error) { return c.api.PairDeviceWithResponse(ctx, b) })
}
func (c *Client) ChallengePairStateWithResponse(ctx context.Context, b ingestcontract.ChallengePairStateJSONRequestBody, ed ...ingestcontract.RequestEditorFn) (*ingestcontract.ChallengePairStateResponse, error) {
	return invoke(c, len(ed), func() (*ingestcontract.ChallengePairStateResponse, error) {
		return c.api.ChallengePairStateWithResponse(ctx, b)
	})
}
func (c *Client) ConfirmPairStateWithResponse(ctx context.Context, b ingestcontract.ConfirmPairStateJSONRequestBody, ed ...ingestcontract.RequestEditorFn) (*ingestcontract.ConfirmPairStateResponse, error) {
	return invoke(c, len(ed), func() (*ingestcontract.ConfirmPairStateResponse, error) {
		return c.api.ConfirmPairStateWithResponse(ctx, b)
	})
}
func (c *Client) ExchangeDeviceTokenWithResponse(ctx context.Context, b ingestcontract.ExchangeDeviceTokenJSONRequestBody, ed ...ingestcontract.RequestEditorFn) (*ingestcontract.ExchangeDeviceTokenResponse, error) {
	return invoke(c, len(ed), func() (*ingestcontract.ExchangeDeviceTokenResponse, error) {
		return c.api.ExchangeDeviceTokenWithResponse(ctx, b)
	})
}
