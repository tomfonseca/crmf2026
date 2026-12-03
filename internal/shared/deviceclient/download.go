package deviceclient

import (
	"context"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
)

const MaxReleaseBytes int64 = 192 << 20

// DownloadClient is a separate, read-only capability. Destinations are canonical
// paths on the original HTTPS origin, never manifest-selected hosts or redirects.
// Tokens live only in request memory. No retry, cookies, proxy or persisted URLs.
type DownloadClient struct {
	wire    *wire
	timeout time.Duration
}

// NewDownload clones the same trust/origin policy as identity traffic. Timeout
// covers headers AND consumption of the streaming body and may only be reduced.
func NewDownload(c Config, timeout time.Duration) (*DownloadClient, error) {
	if timeout == 0 {
		timeout = 2 * time.Minute
	}
	if timeout <= 0 || timeout > 2*time.Minute {
		return nil, ErrConfig
	}
	base, e := New(c)
	if e != nil {
		return nil, e
	}
	base.wire.slots = make(chan struct{}, 1)
	return &DownloadClient{base.wire, timeout}, nil
}
func (c *DownloadClient) Close() {
	if c != nil && c.wire != nil {
		c.wire.close()
	}
}
func (c *DownloadClient) Origin() string {
	if c == nil || c.wire == nil {
		return ""
	}
	return "https://" + c.wire.host
}
func downloadPath(path string) bool {
	if len(path) < 2 || len(path) > 1024 || path[0] != '/' {
		return false
	}
	for _, segment := range strings.Split(path[1:], "/") {
		if segment == "" || segment == "." || segment == ".." || len(segment) > 128 {
			return false
		}
		for _, ch := range segment {
			switch {
			case ch >= 'a' && ch <= 'z', ch >= 'A' && ch <= 'Z', ch >= '0' && ch <= '9', ch == '-', ch == '_', ch == '.':
			default:
				return false
			}
		}
	}
	return true
}
func downloadHeaders(r *http.Response, kind string, exact, max int64) bool {
	if r.StatusCode != 200 || r.Uncompressed || len(r.Trailer) != 0 || r.ContentLength > max || exact > 0 && r.ContentLength != exact || len(r.Header.Values("Content-Encoding")) != 0 || len(r.Header.Values("Set-Cookie")) != 0 || len(r.Header.Values("Content-Range")) != 0 || len(r.Header.Values("Content-Type")) != 1 {
		return false
	}
	media, params, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != kind {
		return false
	}
	for key, value := range params {
		if kind != "application/json" || key != "charset" || !strings.EqualFold(value, "utf-8") {
			return false
		}
	}
	return true
}

type downloadBody struct {
	ctx      context.Context
	response *http.Response
}

func (r downloadBody) Read(p []byte) (int, error) {
	if r.ctx.Err() != nil || len(r.response.Trailer) != 0 {
		return 0, ErrUnavailable
	}
	n, e := r.response.Body.Read(p)
	if len(r.response.Trailer) != 0 || r.ctx.Err() != nil {
		return n, ErrUnavailable
	}
	return n, e
}
func (c *DownloadClient) read(ctx context.Context, token, path, kind string, exact, max int64, consume func(io.Reader) error) error {
	if c == nil || c.wire == nil || !rawToken(token) || !downloadPath(path) || consume == nil || ctx.Err() != nil || c.wire.life.Err() != nil {
		return ErrUnavailable
	}
	w := c.wire
	// One in-flight download per capability, including its body consumer.
	select {
	case w.slots <- struct{}{}:
		defer func() { <-w.slots }()
	default:
		return ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	stop := context.AfterFunc(w.life, cancel)
	defer stop()
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, c.Origin()+path, nil)
	if e != nil {
		return ErrUnavailable
	}
	req.Close = true
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", kind)
	req.Header.Set("User-Agent", "CRMF-Release/1")
	response, e := w.http.Do(req)
	if e != nil {
		return ErrUnavailable
	}
	defer func() { _ = response.Body.Close() }()
	if !downloadHeaders(response, kind, exact, max) {
		return ErrUnavailable
	}
	body := &io.LimitedReader{R: downloadBody{ctx, response}, N: max + 1}
	if consume(body) != nil {
		return ErrUnavailable
	}
	// Require complete consumption; no hidden suffix/trailers or partial success.
	var probe [1]byte
	n, e := body.Read(probe[:])
	if n != 0 || e != io.EOF || body.N == 0 || len(response.Trailer) != 0 || ctx.Err() != nil {
		return ErrUnavailable
	}
	return nil
}
func (c *DownloadClient) Descriptor(ctx context.Context, token, path string) ([]byte, error) {
	var raw []byte
	e := c.read(ctx, token, path, "application/json", 0, 4096, func(r io.Reader) error {
		var err error
		raw, err = io.ReadAll(r)
		if err != nil || len(raw) == 0 || len(raw) > 4096 {
			return ErrUnavailable
		}
		return nil
	})
	if e != nil {
		return nil, ErrUnavailable
	}
	return raw, nil
}

// Artifact requires the signed exact length before opening the request. The
// consumer must independently verify its hash/signatures and conserve failures.
func (c *DownloadClient) Artifact(ctx context.Context, token, path string, size int64, consume func(io.Reader) error) error {
	if size < 1 || size > MaxReleaseBytes {
		return ErrUnavailable
	}
	return c.read(ctx, token, path, "application/octet-stream", size, size, consume)
}
