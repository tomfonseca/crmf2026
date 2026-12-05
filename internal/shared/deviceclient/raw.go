package deviceclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

const MaxRawBytes = 4 << 20
const MaxInlineBytes = 256 << 10

var (
	ErrRawMissing  = errors.New("raw reservation not confirmed for original device")
	ErrRawConflict = errors.New("raw attempt already exists; inspect explicitly")
	ErrRawDenied   = errors.New("raw operation denied; preserve original identity and sealed batch")
	ErrRawLimited  = errors.New("raw operation limited; preserve sealed batch; no automatic replay")
)

// RawClient is a SEPARATE capability: bearer-bound raw operations only. The
// five-method identity Client remains unable to send bearer/upload requests.
// No mutable generated client, request editors, destination or arbitrary headers.
type RawClient struct {
	wire     *wire
	identity rawprotocol.Identity
}

func NewRaw(c Config, identity rawprotocol.Identity) (*RawClient, error) {
	if !identity.Valid() {
		return nil, ErrConfig
	}
	base, e := New(c)
	if e != nil {
		return nil, e
	}
	base.wire.raw = true
	return &RawClient{base.wire, identity}, nil
}
func (c *RawClient) Close() {
	if c != nil && c.wire != nil {
		c.wire.close()
	}
}
func (c *RawClient) Origin() string {
	if c == nil || c.wire == nil {
		return ""
	}
	return "https://" + c.wire.host
}
func (c *RawClient) Identity() rawprotocol.Identity {
	if c == nil {
		return rawprotocol.Identity{}
	}
	return c.identity
}
func canonicalUUID(s string) bool {
	id, e := uuid.Parse(s)
	return e == nil && id != uuid.Nil && id.String() == s
}
func rawRoute(method, path string) bool {
	if coldRoute(method, path) {
		return true
	}
	if path == "/v1/devices/capture-authorization" {
		return method == "GET"
	}
	if path == "/v1/batches" || path == "/v1/batches/inline" {
		return method == "POST"
	}
	prefix := "/v1/batches/"
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(path, prefix), "/")
	if len(parts) == 2 && parts[0] == "by-request" {
		return method == "GET" && canonicalUUID(parts[1])
	}
	if len(parts) < 1 || !canonicalUUID(parts[0]) {
		return false
	}
	if len(parts) == 1 {
		return method == "GET"
	}
	return len(parts) == 2 && (parts[1] == "content" && method == "PUT" || parts[1] == "complete" && method == "POST" || parts[1] == "processing" && (method == "POST" || method == "GET"))
}
func rawToken(s string) bool {
	if len(s) < 1 || len(s) > 4096 {
		return false
	}
	for _, c := range s {
		if c < 33 || c > 126 {
			return false
		}
	}
	return true
}
func (c *RawClient) request(ctx context.Context, method, path, token string, key uuid.UUID, body []byte) (rawprotocol.Status, error) {
	var zero rawprotocol.Status
	if c == nil || c.wire == nil || !rawToken(token) || !rawRoute(method, path) {
		return zero, ErrUnavailable
	}
	req, e := http.NewRequestWithContext(ctx, method, c.Origin()+path, bytes.NewReader(body))
	if e != nil {
		return zero, ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if path == "/v1/batches" {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key.String())
	} else if method == "PUT" {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	response, e := c.wire.Do(req)
	if e != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = response.Body.Close() }()
	data, e := io.ReadAll(response.Body)
	if e != nil {
		return zero, ErrUnavailable
	} // private wire already bounded/buffered.
	switch response.StatusCode {
	case 401, 403:
		return zero, ErrRawDenied
	case 404:
		return zero, ErrRawMissing
	case 409:
		return zero, ErrRawConflict
	case 429:
		return zero, ErrRawLimited
	}
	if response.StatusCode != 200 && response.StatusCode != 201 {
		return zero, ErrUnavailable
	}
	status, e := rawprotocol.Decode(data)
	if e != nil || status.Identity != c.identity {
		return zero, ErrUnavailable
	}
	return status, nil
}
func (c *RawClient) Reserve(ctx context.Context, token string, key uuid.UUID, a batchmeta.Announcement) (rawprotocol.Status, error) {
	var zero rawprotocol.Status
	b, e := json.Marshal(a)
	if e != nil || key == uuid.Nil || a.Size > MaxRawBytes {
		return zero, ErrUnavailable
	}
	if _, e = batchmeta.Decode(bytes.NewReader(b)); e != nil {
		return zero, ErrUnavailable
	}
	return c.request(ctx, "POST", "/v1/batches", token, key, b)
}
func (c *RawClient) InspectByRequest(ctx context.Context, token string, key uuid.UUID) (rawprotocol.Status, error) {
	return c.request(ctx, "GET", "/v1/batches/by-request/"+key.String(), token, uuid.Nil, nil)
}
func (c *RawClient) Inspect(ctx context.Context, token string, id uuid.UUID) (rawprotocol.Status, error) {
	return c.request(ctx, "GET", "/v1/batches/"+id.String(), token, uuid.Nil, nil)
}
func (c *RawClient) Upload(ctx context.Context, token string, id uuid.UUID, body []byte) (rawprotocol.Status, error) {
	if len(body) < 1 || len(body) > MaxRawBytes {
		return rawprotocol.Status{}, ErrUnavailable
	}
	return c.request(ctx, "PUT", "/v1/batches/"+id.String()+"/content", token, uuid.Nil, body)
}
func (c *RawClient) Complete(ctx context.Context, token string, id uuid.UUID) (rawprotocol.Status, error) {
	return c.request(ctx, "POST", "/v1/batches/"+id.String()+"/complete", token, uuid.Nil, nil)
}

func (w *wire) doRaw(req *http.Request) (*http.Response, error) {
	if w.life.Err() != nil || req.Context().Err() != nil {
		return nil, ErrUnavailable
	}
	select {
	case w.slots <- struct{}{}:
		defer func() { <-w.slots }()
	default:
		return nil, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(req.Context(), w.limits.RequestTimeout)
	defer cancel()
	stop := context.AfterFunc(w.life, cancel)
	defer stop()
	u := req.URL
	if u == nil || u.Scheme != "https" || u.Host != w.host || req.Host != w.host || u.User != nil || u.Opaque != "" || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !rawRoute(req.Method, u.Path) {
		return nil, ErrUnavailable
	}
	reserve := u.Path == "/v1/batches"
	cold := u.Path == "/v1/batches/cold"
	inline := u.Path == "/v1/batches/inline" || cold
	upload := req.Method == "PUT" || inline
	for name, values := range req.Header {
		if len(values) != 1 {
			return nil, ErrUnavailable
		}
		switch name {
		case "Authorization":
			if !strings.HasPrefix(values[0], "Bearer ") || !rawToken(strings.TrimPrefix(values[0], "Bearer ")) {
				return nil, ErrUnavailable
			}
		case "Content-Type":
			if !reserve && !upload || reserve && values[0] != "application/json" || upload && values[0] != "application/octet-stream" {
				return nil, ErrUnavailable
			}
		case "Idempotency-Key":
			if !reserve && !inline || !canonicalUUID(values[0]) {
				return nil, ErrUnavailable
			}
		case "X-Crmf-Announcement":
			if !inline || cold && !validColdHeader(values[0]) || !cold && !validInlineHeader(values[0]) {
				return nil, ErrUnavailable
			}
		default:
			return nil, ErrUnavailable
		}
	}
	if inline && (req.Header.Get("Idempotency-Key") == "" || req.Header.Get("X-CRMF-Announcement") == "") {
		return nil, ErrUnavailable
	}
	if len(req.Header.Values("Authorization")) != 1 || reserve && (req.Header.Get("Idempotency-Key") == "" || req.Header.Get("Content-Type") == "") || upload && req.Header.Get("Content-Type") == "" {
		return nil, ErrUnavailable
	}
	limit := int64(0)
	if reserve {
		limit = 4096
	}
	if upload {
		limit = MaxRawBytes
	}
	if inline {
		limit = MaxInlineBytes
	}
	if inline && req.ContentLength < 1 || req.ContentLength < 0 || req.ContentLength > limit {
		return nil, ErrUnavailable
	}
	var body []byte
	var e error
	if req.Body != nil {
		body, e = io.ReadAll(io.LimitReader(req.Body, limit+1))
		_ = req.Body.Close()
	}
	if e != nil || int64(len(body)) != req.ContentLength || int64(len(body)) > limit {
		return nil, ErrUnavailable
	}
	outgoing, e := http.NewRequestWithContext(ctx, req.Method, "https://"+w.host+u.Path, bytes.NewReader(body))
	if e != nil {
		return nil, ErrUnavailable
	}
	outgoing.GetBody = nil
	outgoing.Close = true
	outgoing.Header = req.Header.Clone()
	outgoing.Header.Set("Accept", "application/json, application/problem+json")
	outgoing.Header.Set("User-Agent", "CRMF-Raw/1")
	if req.Method == http.MethodGet && coldRoute(req.Method, u.Path) {
		outgoing.Header.Set("X-CRMF-Cold-Validation", "1")
	}
	return w.finish(ctx, outgoing, func(status int, data []byte) bool {
		if status >= 400 {
			return validResponse(u.Path, status, data)
		}
		if coldRoute(req.Method, u.Path) {
			return (cold && status == 202 || !cold && status == 200) && decodeCold(data, cold)
		}
		if reserve && status != 201 || !reserve && status != 200 {
			return false
		}
		if u.Path == "/v1/devices/capture-authorization" {
			_, e := rawprotocol.DecodeCapture(data)
			return e == nil
		}
		if inline || strings.HasSuffix(u.Path, "/processing") {
			_, e := rawprotocol.DecodeProcessing(data)
			return e == nil
		}
		_, e := rawprotocol.Decode(data)
		return e == nil
	})
}
