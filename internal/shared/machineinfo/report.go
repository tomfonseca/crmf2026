// Package machineinfo defines bounded, non-authoritative device inventory.
// No host names, network addresses, serial numbers, credentials or ERP rows.
package machineinfo

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

var ErrInvalid = errors.New("machine inventory invalid")

const MaxBytes = 4096
const MaxInteger int64 = 9007199254740991

type Report struct {
	Schema      int              `json:"schema_version"`
	OS          *OperatingSystem `json:"os"`
	Processor   *Processor       `json:"processor"`
	MemoryBytes *int64           `json:"memory_bytes"`
	Volumes     []Volume         `json:"volumes"`
}
type OperatingSystem struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	Architecture string `json:"architecture"`
}
type Processor struct {
	Model             *string `json:"model"`
	PhysicalCores     *int    `json:"physical_cores"`
	LogicalProcessors int     `json:"logical_processors"`
}
type Volume struct {
	Unit  string `json:"unit"`
	Total int64  `json:"total_bytes"`
	Used  int64  `json:"used_bytes"`
	Free  int64  `json:"free_bytes"`
}

func text(s string, max int) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, unicode.IsControl)
}
func (r Report) Valid() bool {
	if r.Schema != 1 || r.MemoryBytes != nil && (*r.MemoryBytes <= 0 || *r.MemoryBytes > MaxInteger) || len(r.Volumes) > 26 {
		return false
	}
	if o := r.OS; o != nil && (!text(o.Name, 100) || !text(o.Version, 64) || (o.Architecture != "amd64" && o.Architecture != "386")) {
		return false
	}
	if p := r.Processor; p != nil && ((p.Model != nil && !text(*p.Model, 100)) || p.LogicalProcessors < 1 || p.LogicalProcessors > 4096 || (p.PhysicalCores != nil && (*p.PhysicalCores < 1 || *p.PhysicalCores > p.LogicalProcessors))) {
		return false
	}
	seen := map[string]bool{}
	for _, v := range r.Volumes {
		if len(v.Unit) != 2 || v.Unit[0] < 'A' || v.Unit[0] > 'Z' || v.Unit[1] != ':' || seen[v.Unit] || v.Total <= 0 || v.Total > MaxInteger || v.Free < 0 || v.Free > v.Total || v.Used < 0 || v.Used != v.Total-v.Free {
			return false
		}
		seen[v.Unit] = true
	}
	return true
}

// duplicateFree walks the bounded token stream, including nested objects.
func duplicateFree(d *json.Decoder, depth int) bool {
	if depth > 8 {
		return false
	}
	t, e := d.Token()
	if e != nil {
		return false
	}
	if t == json.Delim('{') {
		seen := map[string]bool{}
		for d.More() {
			k, e := d.Token()
			s, ok := k.(string)
			if e != nil || !ok || seen[s] {
				return false
			}
			seen[s] = true
			if !duplicateFree(d, depth+1) {
				return false
			}
		}
		t, e = d.Token()
		return e == nil && t == json.Delim('}')
	}
	if t == json.Delim('[') {
		for d.More() {
			if !duplicateFree(d, depth+1) {
				return false
			}
		}
		t, e = d.Token()
		return e == nil && t == json.Delim(']')
	}
	_, delimiter := t.(json.Delim)
	return !delimiter
}
func required(raw []byte, keys ...string) (map[string]json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != len(keys) {
		return nil, false
	}
	for _, key := range keys {
		if _, ok := fields[key]; !ok {
			return nil, false
		}
	}
	return fields, true
}
func Decode(raw []byte) (Report, error) {
	var r Report
	if len(raw) == 0 || len(raw) > MaxBytes {
		return r, ErrInvalid
	}
	tokens := json.NewDecoder(bytes.NewReader(raw))
	if !duplicateFree(tokens, 0) {
		return r, ErrInvalid
	}
	if _, e := tokens.Token(); e != io.EOF {
		return r, ErrInvalid
	}
	fields, ok := required(raw, "schema_version", "os", "processor", "memory_bytes", "volumes")
	if !ok {
		return r, ErrInvalid
	}
	for _, nested := range []struct {
		name string
		keys []string
	}{{"os", []string{"name", "version", "architecture"}}, {"processor", []string{"model", "physical_cores", "logical_processors"}}} {
		if !bytes.Equal(bytes.TrimSpace(fields[nested.name]), []byte("null")) {
			if _, ok := required(fields[nested.name], nested.keys...); !ok {
				return r, ErrInvalid
			}
		}
	}
	var volumes []json.RawMessage
	if json.Unmarshal(fields["volumes"], &volumes) != nil {
		return r, ErrInvalid
	}
	for _, v := range volumes {
		if _, ok := required(v, "unit", "total_bytes", "used_bytes", "free_bytes"); !ok {
			return r, ErrInvalid
		}
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || !r.Valid() {
		return Report{}, ErrInvalid
	}
	return r, nil
}
