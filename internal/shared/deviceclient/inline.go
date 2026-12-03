package deviceclient

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

// ErrInlineRetryable is exclusive to the E08 idempotent route. It never
// authorizes replay of legacy reservation/upload/processing operations.
var ErrInlineRetryable = errors.New("inline transient failure; retry only original sealed identity")
var ErrInlineRejected = errors.New("inline rejected; inspect original sealed batch")

func validInlineHeader(value string) bool {
	if len(value) > base64.RawURLEncoding.EncodedLen(batchmeta.MaxMetadataBytes) {
		return false
	}
	data, e := base64.RawURLEncoding.Strict().DecodeString(value)
	if e != nil {
		return false
	}
	a, e := batchmeta.Decode(bytes.NewReader(data))
	canonical, _ := json.Marshal(a)
	return e == nil && a.Version == 2 && bytes.Equal(data, canonical)
}

// Inline performs ONE attempt. Repetition is safe only under E08's durable
// idempotency contract, using this same key, canonical announcement and bytes.
func (c *RawClient) Inline(ctx context.Context, token string, key uuid.UUID, a batchmeta.Announcement, body []byte) (rawprotocol.Processing, error) {
	var zero rawprotocol.Processing
	encoded, e := json.Marshal(a)
	sum := sha256.Sum256(body)
	if c == nil || c.wire == nil || !rawToken(token) || key == uuid.Nil || e != nil || a.Version != 2 || len(body) < 1 || len(body) > MaxInlineBytes || int64(len(body)) != a.Size || hex.EncodeToString(sum[:]) != a.SHA256 {
		return zero, ErrInlineRejected
	}
	header := base64.RawURLEncoding.EncodeToString(encoded)
	if !validInlineHeader(header) {
		return zero, ErrInlineRejected
	}
	req, e := http.NewRequestWithContext(ctx, "POST", c.Origin()+"/v1/batches/inline", bytes.NewReader(body))
	if e != nil {
		return zero, ErrInlineRejected
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", key.String())
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-CRMF-Announcement", header)
	response, e := c.wire.Do(req)
	if e != nil {
		return zero, e
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == 429 || response.StatusCode >= 500 {
		return zero, ErrInlineRetryable
	}
	if response.StatusCode == 409 {
		return zero, ErrRawConflict
	}
	if response.StatusCode == 401 || response.StatusCode == 403 {
		return zero, ErrRawDenied
	}
	if response.StatusCode != 200 {
		return zero, ErrInlineRejected
	}
	data, e := io.ReadAll(response.Body)
	if e != nil {
		return zero, ErrUnavailable
	}
	p, e := rawprotocol.DecodeProcessing(data)
	if e != nil || p.Receipt.Identity != c.identity || p.Receipt.RequestID != key || p.Receipt.Announcement != a {
		return zero, ErrInlineRejected
	}
	return p, nil
}
