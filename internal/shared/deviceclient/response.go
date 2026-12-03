package deviceclient

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"strconv"
	"time"

	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/google/uuid"
)

// Protocol responses are flat, exact objects. No duplicate/extra/null keys or
// trailing document, even if encoding/json's permissive struct parser allows it.
func validResponse(path string, status int, data []byte) bool {
	if path == "/v1/devices/install/prevalidate" && status == 200 {
		_, e := installprotocol.DecodeDestination(data)
		return e == nil
	}
	fields := []string{"challenge_id", "nonce", "expires_at"}
	switch {
	case status >= 400 && status <= 599:
		fields = []string{"type", "title", "status"}
	case path == "/v1/devices/pair" && status == 201 || path == "/v1/devices/pair-state/confirm" && status == 200:
		fields = []string{"device_id", "tenant_id", "store_id"}
	case path == "/v1/devices/token" && status == 200:
		fields = []string{"access_token", "token_type", "expires_at"}
	case (path == "/v1/devices/challenge" || path == "/v1/devices/pair-state/challenge") && status == 200:
	default:
		return false
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	first, e := d.Token()
	if e != nil || first != json.Delim('{') {
		return false
	}
	values := make(map[string]string, 3)
	for d.More() {
		k, e := d.Token()
		if e != nil {
			return false
		}
		key, ok := k.(string)
		if !ok {
			return false
		}
		found := false
		for _, f := range fields {
			if f == key {
				found = true
			}
		}
		if !found {
			return false
		}
		if _, duplicate := values[key]; duplicate {
			return false
		}
		v, e := d.Token()
		if e != nil {
			return false
		}
		if key == "status" {
			n, ok := v.(json.Number)
			if !ok {
				return false
			}
			parsed, e := strconv.Atoi(n.String())
			if e != nil || parsed != status {
				return false
			}
			values[key] = n.String()
		} else {
			s, ok := v.(string)
			if !ok || s == "" {
				return false
			}
			values[key] = s
		}
	}
	end, e := d.Token()
	if e != nil || end != json.Delim('}') || len(values) != 3 {
		return false
	}
	if _, e = d.Token(); e != io.EOF {
		return false
	}
	for k, v := range values {
		switch k {
		case "device_id", "tenant_id", "store_id", "challenge_id":
			id, e := uuid.Parse(v)
			if e != nil || id == uuid.Nil || id.String() != v {
				return false
			}
		case "nonce":
			if len(v) != 43 {
				return false
			}
			b, e := base64.RawURLEncoding.Strict().DecodeString(v)
			if e != nil || len(b) != 32 || base64.RawURLEncoding.EncodeToString(b) != v {
				return false
			}
		case "expires_at":
			if _, e := time.Parse(time.RFC3339Nano, v); e != nil {
				return false
			}
		case "token_type":
			if v != "Bearer" {
				return false
			}
		case "access_token":
			if len(v) > 4096 {
				return false
			}
		}
	}
	return true
}
