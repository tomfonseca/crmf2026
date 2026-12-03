package deviceclient

import (
	"context"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
	"io"
	"net/http"
)

func (c *RawClient) CaptureAuthorization(ctx context.Context, token string) (rawprotocol.CaptureAuthorization, error) {
	var zero rawprotocol.CaptureAuthorization
	if c == nil || c.wire == nil || !rawToken(token) {
		return zero, ErrUnavailable
	}
	req, e := http.NewRequestWithContext(ctx, "GET", c.Origin()+"/v1/devices/capture-authorization", nil)
	if e != nil {
		return zero, ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	response, e := c.wire.Do(req)
	if e != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = response.Body.Close() }()
	data, e := io.ReadAll(response.Body)
	if e != nil || response.StatusCode != 200 {
		return zero, ErrUnavailable
	}
	a, e := rawprotocol.DecodeCapture(data)
	if e != nil || a.Identity != c.identity {
		return zero, ErrUnavailable
	}
	return a, nil
}

// Processing has no redirect, destination selector, transparent POST retry or
// deletion grant. write=false is the only recovery action after uncertain POST.
func (c *RawClient) Processing(ctx context.Context, token string, batch uuid.UUID, write bool) (rawprotocol.Processing, error) {
	var zero rawprotocol.Processing
	if c == nil || c.wire == nil || !rawToken(token) || batch == uuid.Nil {
		return zero, ErrUnavailable
	}
	method := "GET"
	if write {
		method = "POST"
	}
	req, e := http.NewRequestWithContext(ctx, method, c.Origin()+"/v1/batches/"+batch.String()+"/processing", nil)
	if e != nil {
		return zero, ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	response, e := c.wire.Do(req)
	if e != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = response.Body.Close() }()
	data, e := io.ReadAll(response.Body)
	if e != nil || response.StatusCode != 200 {
		return zero, ErrUnavailable
	}
	p, e := rawprotocol.DecodeProcessing(data)
	if e != nil || p.Receipt.Identity != c.identity || p.Receipt.BatchID != batch || write && !p.Processed {
		return zero, ErrUnavailable
	}
	return p, nil
}
