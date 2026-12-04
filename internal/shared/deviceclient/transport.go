package deviceclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
)

type wire struct {
	onUnauthorized func()
	host           string
	raw            bool
	limits         Limits
	http           *http.Client
	transport      *http.Transport
	life           context.Context
	cancel         context.CancelFunc
	slots          chan struct{}
}

func newWire(host string, roots *x509.CertPool, l Limits) *wire {
	life, cancel := context.WithCancel(context.Background())
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	tr := &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: l.DialTimeout, KeepAlive: -1}).DialContext, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS13, RootCAs: roots, NextProtos: []string{"http/1.1"}, SessionTicketsDisabled: true}, Protocols: protocols, TLSHandshakeTimeout: l.TLSHandshakeTimeout, ResponseHeaderTimeout: l.HeaderTimeout, MaxResponseHeaderBytes: l.MaxHeaderBytes, DisableCompression: true, DisableKeepAlives: true, MaxConnsPerHost: l.MaxConcurrent}
	return &wire{host: host, limits: l, http: &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, transport: tr, life: life, cancel: cancel, slots: make(chan struct{}, l.MaxConcurrent)}
}
func (w *wire) close() { w.cancel(); w.transport.CloseIdleConnections() }
func allowedPath(path string) bool {
	switch path {
	case "/v1/devices/install/prevalidate", "/v1/devices/pair", "/v1/devices/challenge", "/v1/devices/token", "/v1/devices/pair-state/challenge", "/v1/devices/pair-state/confirm":
		return true
	}
	return false
}
func (w *wire) Do(req *http.Request) (*http.Response, error) {
	if w.raw {
		return w.doRaw(req)
	}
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
	if u == nil || req.Method != "POST" || u.Scheme != "https" || u.Host != w.host || req.Host != w.host || u.User != nil || u.Opaque != "" || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !allowedPath(u.Path) || req.Body == nil {
		return nil, ErrUnavailable
	}
	for name, values := range req.Header {
		if !strings.EqualFold(name, "Content-Type") || len(values) != 1 || values[0] != "application/json" {
			return nil, ErrUnavailable
		}
	}
	if req.Header.Get("Content-Type") != "application/json" || req.ContentLength > 4096 {
		return nil, ErrUnavailable
	}
	body, e := io.ReadAll(io.LimitReader(req.Body, 4097))
	_ = req.Body.Close()
	if e != nil || len(body) > 4096 {
		return nil, ErrUnavailable
	}
	outgoing, e := http.NewRequestWithContext(ctx, "POST", "https://"+w.host+u.Path, bytes.NewReader(body))
	if e != nil {
		return nil, ErrUnavailable
	}
	outgoing.GetBody = nil
	outgoing.Close = true
	outgoing.Header.Set("Content-Type", "application/json")
	outgoing.Header.Set("Accept", "application/json, application/problem+json")
	outgoing.Header.Set("User-Agent", "CRMF-Device/1")
	return w.finish(ctx, outgoing, func(status int, data []byte) bool { return validResponse(u.Path, status, data) })
}

func (w *wire) finish(ctx context.Context, outgoing *http.Request, check func(int, []byte) bool) (_ *http.Response, err error) {
	raw, e := w.http.Do(outgoing)
	if e != nil {
		if outgoing.URL.Path == "/v1/batches/inline" && w.life.Err() == nil {
			return nil, errors.Join(ErrUnavailable, ErrInlineRetryable)
		}
		return nil, ErrUnavailable
	}
	defer func() { _ = raw.Body.Close() }()
	defer func() {
		if err != nil {
			err = httpFailure{raw.StatusCode, err}
		}
	}()
	if raw.StatusCode == 401 && w.onUnauthorized != nil {
		w.onUnauthorized()
	}
	if outgoing.URL.Path == "/v1/devices/install/prevalidate" && raw.StatusCode == 200 && (len(raw.Header.Values("X-CRMF-Installer-Protocol")) != 1 || raw.Header.Get("X-CRMF-Installer-Protocol") != "1") {
		return nil, ErrUnavailable
	}
	if raw.StatusCode >= 300 && raw.StatusCode < 400 || raw.ContentLength > w.limits.MaxResponseBytes || raw.Uncompressed || len(raw.Trailer) != 0 || len(raw.Header.Values("Content-Encoding")) != 0 || len(raw.Header.Values("Set-Cookie")) != 0 || raw.Header.Get("Cache-Control") != "no-store" || len(raw.Header.Values("Cache-Control")) != 1 {
		return nil, ErrUnavailable
	}
	contentType, params, e := mime.ParseMediaType(raw.Header.Get("Content-Type"))
	if e != nil || len(raw.Header.Values("Content-Type")) != 1 {
		return nil, ErrUnavailable
	}
	for k, v := range params {
		if k != "charset" || !strings.EqualFold(v, "utf-8") {
			return nil, ErrUnavailable
		}
	}
	wantType := "application/json"
	if raw.StatusCode >= 400 {
		wantType = "application/problem+json"
	}
	if contentType != wantType {
		return nil, ErrUnavailable
	}
	data, e := io.ReadAll(io.LimitReader(raw.Body, w.limits.MaxResponseBytes+1))
	if e != nil && outgoing.URL.Path == "/v1/batches/inline" && w.life.Err() == nil {
		return nil, errors.Join(ErrUnavailable, ErrInlineRetryable)
	}
	if e != nil || len(raw.Trailer) != 0 || int64(len(data)) > w.limits.MaxResponseBytes || ctx.Err() != nil || !check(raw.StatusCode, data) {
		return nil, ErrUnavailable
	}
	// Fully buffer under the deadline/size bound before generated io.ReadAll.
	// Never return a live network body or request carrying enrollment credentials.
	safe := *raw
	safe.Body = io.NopCloser(bytes.NewReader(data))
	safe.Request = nil
	safe.Trailer = nil
	safe.Header = make(http.Header)
	for _, k := range []string{"Content-Type", "Cache-Control", "Pragma", "X-Content-Type-Options", "Retry-After", "X-CRMF-Config-Capabilities"} {
		for _, v := range raw.Header.Values(k) {
			safe.Header.Add(k, v)
		}
	}
	return &safe, nil
}
