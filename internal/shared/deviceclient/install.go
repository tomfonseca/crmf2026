package deviceclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/crmf/crmf/internal/shared/paircode"
)

var (
	ErrInstallationCodeRejected     = errors.New("installation code rejected")
	ErrInstallationStoreUnavailable = errors.New("installation store unavailable")
	ErrInstallationPlanUnavailable  = errors.New("installation plan unavailable")
	ErrInstallationAttemptsLimited  = errors.New("installation attempts limited")
)

// PrevalidateInstallation observes the destination of a pending reservation.
// No enrollment or key is created, and no code is consumed or persisted. The
// same restricted, single-attempt TLS transport as device authentication is used.
func (c *Client) PrevalidateInstallation(ctx context.Context, code string) (installprotocol.Destination, error) {
	var zero installprotocol.Destination
	if c == nil || c.wire == nil || !paircode.Valid(code) {
		return zero, ErrUnavailable
	}
	body, e := json.Marshal(struct {
		Code string `json:"code"`
	}{code})
	if e != nil {
		return zero, ErrUnavailable
	}
	defer clear(body)
	request, e := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+c.wire.host+"/v1/devices/install/prevalidate", bytes.NewReader(body))
	if e != nil {
		return zero, ErrUnavailable
	}
	request.Header.Set("Content-Type", "application/json")
	response, e := c.wire.Do(request)
	if e != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		// The transport has already bounded and validated this problem object.
		// Never surface remote titles, request codes or arbitrary response text.
		var p struct {
			Type string `json:"type"`
		}
		if json.NewDecoder(response.Body).Decode(&p) != nil {
			return zero, ErrUnavailable
		}
		switch {
		case response.StatusCode == 401 && p.Type == "installation_code_rejected":
			return zero, ErrInstallationCodeRejected
		case response.StatusCode == 409 && p.Type == "installation_store_unavailable":
			return zero, ErrInstallationStoreUnavailable
		case response.StatusCode == 503 && p.Type == "installation_plan_unavailable":
			return zero, ErrInstallationPlanUnavailable
		case response.StatusCode == 429 && p.Type == "installation_attempts_limited":
			return zero, ErrInstallationAttemptsLimited
		default:
			return zero, ErrUnavailable
		}
	}
	data, e := io.ReadAll(io.LimitReader(response.Body, 4097))
	if e != nil {
		return zero, ErrUnavailable
	}
	destination, e := installprotocol.DecodeDestination(data)
	if e != nil {
		return zero, ErrUnavailable
	}
	return destination, nil
}
