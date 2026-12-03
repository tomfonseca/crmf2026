package bootstrap

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

// These NEW client routes are NOT implemented by the current central. Never
// substitute /v1/devices/heartbeat or interpret its config as an updater receipt.
const heartbeatRoute = "/v1/devices/updater/heartbeats"
const protocolHeader = "X-CRMF-Updater-Protocol"

// Receipt objects are flat. Accept JSON field order/whitespace differences,
// but not duplicates, missing/unknown keys, case aliases or trailing objects.
func decodeWire(data []byte, v any) error {
	if len(data) == 0 || len(data) > 4096 {
		return ErrUncertain
	}
	shape, e := json.Marshal(v)
	if e != nil {
		return ErrUncertain
	}
	var expected map[string]json.RawMessage
	if json.Unmarshal(shape, &expected) != nil {
		return ErrUncertain
	}
	d := json.NewDecoder(bytes.NewReader(data))
	token, e := d.Token()
	if e != nil || token != json.Delim('{') {
		return ErrUncertain
	}
	seen := map[string]bool{}
	for d.More() {
		token, e = d.Token()
		key, ok := token.(string)
		if e != nil || !ok || seen[key] || expected[key] == nil {
			return ErrUncertain
		}
		seen[key] = true
		var value json.RawMessage
		if d.Decode(&value) != nil {
			return ErrUncertain
		}
	}
	token, e = d.Token()
	if e != nil || token != json.Delim('}') || len(seen) != len(expected) {
		return ErrUncertain
	}
	if _, e = d.Token(); e != io.EOF || json.Unmarshal(data, v) != nil {
		return ErrUncertain
	}
	return nil
}

type Central struct {
	mu           sync.Mutex
	profile      Profile
	identity     *deviceclient.Client
	observation  *deviceclient.OperationalClient
	transport    *http.Transport
	token        []byte
	until        time.Time
	installation uuid.UUID
	publicKey    string
	closed       bool
}

func NewCentral(p Profile, roots *x509.CertPool) (*Central, error) {
	if !p.Valid() {
		return nil, ErrState
	}
	config := deviceclient.Config{Origin: p.Origin, RootCAs: roots}
	id, e := deviceclient.New(config)
	if e != nil {
		return nil, ErrState
	}
	observation, e := deviceclient.NewOperational(config, p.Identity)
	if e != nil {
		id.Close()
		return nil, ErrState
	}
	if roots != nil {
		roots = roots.Clone()
	}
	transport := &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 2 * time.Second, KeepAlive: -1}).DialContext, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}, TLSHandshakeTimeout: 2 * time.Second, ResponseHeaderTimeout: 3 * time.Second, MaxResponseHeaderBytes: 8192, DisableKeepAlives: true, DisableCompression: true, MaxConnsPerHost: 1}
	return &Central{profile: p, identity: id, observation: observation, transport: transport}, nil
}
func (c *Central) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	clear(c.token)
	c.token = nil
	c.identity.Close()
	c.observation.Close()
	c.transport.CloseIdleConnections()
}
func (c *Central) access(ctx context.Context, key ed25519.PrivateKey) (string, error) {
	if c.closed || ctx.Err() != nil {
		return "", ErrState
	}
	if len(c.token) > 0 && time.Until(c.until) > 0 {
		return string(c.token), nil
	}
	clear(c.token)
	c.token = nil
	started := time.Now()
	response, e := c.identity.ChallengeDeviceWithResponse(ctx, ingestcontract.DeviceChallengeInput{DeviceId: c.profile.DeviceID})
	if e != nil || response == nil || response.JSON200 == nil {
		return "", ErrUncertain
	}
	challenge := response.JSON200
	nonce, e := base64.RawURLEncoding.Strict().DecodeString(challenge.Nonce)
	if e != nil || len(nonce) != 32 || challenge.ChallengeId == uuid.Nil {
		return "", ErrUncertain
	}
	defer clear(nonce)
	signature := base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, deviceproof.ChallengeMessage(c.profile.DeviceID, challenge.ChallengeId, nonce)))
	token, e := c.identity.ExchangeDeviceTokenWithResponse(ctx, ingestcontract.DeviceTokenInput{DeviceId: c.profile.DeviceID, ChallengeId: challenge.ChallengeId, Nonce: &challenge.Nonce, Signature: &signature})
	if e != nil || token == nil || token.JSON200 == nil {
		return "", ErrUncertain
	}
	value := token.JSON200.AccessToken
	if len(value) < 1 || len(value) > 4096 {
		return "", ErrUncertain
	}
	for _, ch := range value {
		if ch < 33 || ch > 126 {
			return "", ErrUncertain
		}
	}
	config, e := c.observation.Configuration(ctx, value)
	if e != nil || !config.Valid() || config.Identity != c.profile.Identity {
		return "", ErrUncertain
	}
	// Server-relative TTL plus a monotonic local deadline, NOT host wall-clock
	// authority. Sessions remain in memory; 401 never triggers an automatic replay.
	until := started.Add(config.SessionExpires.Sub(config.ServerTime) - 5*time.Second)
	if time.Until(until) <= 0 {
		return "", ErrUncertain
	}
	c.token = []byte(value)
	c.until = until
	return value, nil
}
func (c *Central) Publish(ctx context.Context, key ed25519.PrivateKey, h Heartbeat) (Receipt, error) {
	return c.request(ctx, key, h, false)
}
func (c *Central) Lookup(ctx context.Context, key ed25519.PrivateKey, h Heartbeat) (Receipt, error) {
	return c.request(ctx, key, h, true)
}

type absentReceipt struct {
	Protocol      string    `json:"protocol"`
	Component     string    `json:"component"`
	ObservationID uuid.UUID `json:"observation_id"`
	rawprotocol.Identity
	Absent bool `json:"absent"`
}

func (c *Central) request(ctx context.Context, key ed25519.PrivateKey, h Heartbeat, lookup bool) (Receipt, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var zero Receipt
	if !h.Valid() || h.Identity != c.profile.Identity || len(key) != ed25519.PrivateKeySize {
		return zero, ErrState
	}
	derived := ed25519.NewKeyFromSeed(key[:32])
	defer clear(derived)
	public := base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	if !bytes.Equal(derived, key) || c.installation != uuid.Nil && c.installation != h.InstallationID || c.publicKey != "" && c.publicKey != public {
		return zero, ErrState
	}
	c.installation = h.InstallationID
	c.publicKey = public
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	token, e := c.access(ctx, key)
	if e != nil {
		return zero, e
	}
	method, path := http.MethodPost, heartbeatRoute
	body, _ := json.Marshal(h)
	if lookup {
		method = http.MethodGet
		path += "/" + h.ObservationID.String()
		body = nil
	}
	if len(body) > 8192 {
		return zero, ErrState
	}
	req, e := http.NewRequestWithContext(ctx, method, c.profile.Origin+path, bytes.NewReader(body))
	if e != nil {
		return zero, ErrState
	}
	req.GetBody = nil
	req.Close = true
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "CRMF-Updater/1")
	if !lookup {
		req.Header.Set("Content-Type", "application/json")
	}
	// Direct RoundTrip: no redirect, cookie jar, proxy, response hook or alternate
	// origin. Fresh non-reusable connections and nil GetBody prevent write retries.
	response, e := c.transport.RoundTrip(req)
	if e != nil {
		return zero, ErrUncertain
	}
	defer response.Body.Close()
	data, re := io.ReadAll(io.LimitReader(response.Body, 4097))
	ce := response.Body.Close()
	if re != nil || ce != nil || len(data) > 4096 || response.ContentLength > 4096 {
		return zero, ErrUncertain
	}
	if response.StatusCode == 401 || response.StatusCode == 403 {
		clear(c.token)
		c.token = nil
		return zero, ErrUncertain
	}
	if values := response.Header.Values(protocolHeader); len(values) != 1 || values[0] != "1" {
		return zero, ErrUnsupported
	}
	cache, media := response.Header.Values("Cache-Control"), response.Header.Values("Content-Type")
	if len(cache) != 1 || cache[0] != "no-store" || len(media) != 1 || media[0] != "application/json" || len(response.Header.Values("Set-Cookie")) != 0 || len(response.Header.Values("Content-Encoding")) != 0 || response.Uncompressed || len(response.TransferEncoding) > 1 {
		return zero, ErrUncertain
	}
	if lookup && response.StatusCode == 404 {
		var absent absentReceipt
		if decodeWire(data, &absent) == nil && absent.Protocol == h.Protocol && absent.Component == "updater" && absent.ObservationID == h.ObservationID && absent.Identity == h.Identity && absent.Absent {
			return zero, ErrNotReceived
		}
		return zero, ErrUncertain
	}
	if response.StatusCode != 200 {
		return zero, ErrUncertain
	}
	var receipt Receipt
	if decodeWire(data, &receipt) != nil || !receipt.Matches(h) {
		return zero, ErrUncertain
	}
	return receipt, nil
}
