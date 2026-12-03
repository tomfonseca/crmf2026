package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/crmf/crmf/internal/server/auth"
)

func decodeInvitationJSON(w http.ResponseWriter, r *http.Request, in *auth.InviteInput) bool {
	var raw json.RawMessage
	if !decodeRequiredJSON(w, r, &raw, []string{"email", "name", "grants"}, "invalid_invitation", "Revise os dados do convite") {
		return false
	}
	valid := func() bool {
		if !invitationJSONValue(json.NewDecoder(bytes.NewReader(raw)), 0) {
			return false
		}
		var shape struct {
			Grants []map[string]json.RawMessage `json:"grants"`
		}
		if json.Unmarshal(raw, &shape) != nil {
			return false
		}
		for _, g := range shape.Grants {
			for k := range g {
				if k != "role" && k != "store_id" && k != "seller_code" {
					return false
				}
			}
		}
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		return d.Decode(in) == nil
	}
	if !valid() {
		problem(w, 400, "invalid_invitation", "Revise os dados do convite")
		return false
	}
	return true
}
func invitationJSONValue(d *json.Decoder, depth int) bool {
	if depth > 8 {
		return false
	}
	t, err := d.Token()
	if err != nil || t == nil {
		return false
	}
	delimiter, ok := t.(json.Delim)
	if !ok {
		return true
	}
	switch delimiter {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			k, err := d.Token()
			key, ok := k.(string)
			if err != nil || !ok || seen[key] {
				return false
			}
			seen[key] = true
			if !invitationJSONValue(d, depth+1) {
				return false
			}
		}
		end, err := d.Token()
		return err == nil && end == json.Delim('}')
	case '[':
		for d.More() {
			if !invitationJSONValue(d, depth+1) {
				return false
			}
		}
		end, err := d.Token()
		return err == nil && end == json.Delim(']')
	default:
		return false
	}
}
