package machineinfo

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUnknownIsNotMeasuredZero(t *testing.T) {
	r := Report{Schema: 1}
	b, _ := json.Marshal(r)
	parsed, e := Decode(b)
	if e != nil || parsed.MemoryBytes != nil || parsed.Volumes != nil || parsed.Processor != nil {
		t.Fatal("unknown inventory fabricated")
	}
	var zero int64
	r.MemoryBytes = &zero
	if r.Valid() {
		t.Fatal("zero installed RAM accepted")
	}
}
func TestVolumesConserveCapacityAndRejectDuplicates(t *testing.T) {
	r := Report{Schema: 1, Volumes: []Volume{{Unit: "C:", Total: 100, Free: 0, Used: 100}}}
	b, _ := json.Marshal(r)
	if _, e := Decode(b); e != nil {
		t.Fatal(e)
	}
	r.Volumes[0].Used = 99
	if r.Valid() {
		t.Fatal("inconsistent used capacity")
	}
	r.Volumes[0].Used = 100
	r.Volumes = append(r.Volumes, r.Volumes[0])
	if r.Valid() {
		t.Fatal("duplicate volume double counted")
	}
}
func TestInventoryRejectsSecretsAndAmbiguousJSON(t *testing.T) {
	for _, raw := range []string{
		`{"schema_version":1}`,
		`{"schema_version":1,"os":null,"processor":null,"memory_bytes":null,"volumes":[{"unit":"C:","total_bytes":100,"free_bytes":100}]}`,
		`{"schema_version":1,"schema_version":1}`,
		`{"schema_version":1,"password":"never"}`,
		`{"schema_version":1,"os":{"name":"Windows","name":"Other","version":"10.0","architecture":"amd64"}}`,
		`{"schema_version":1,"volumes":[{"unit":"C:\\private\\secret","total_bytes":100,"used_bytes":1,"free_bytes":99}]}`,
		`{"schema_version":1} {}`,
		strings.Repeat(" ", MaxBytes+1),
	} {
		if _, e := Decode([]byte(raw)); e == nil {
			t.Fatal("ambiguous or excessive inventory accepted")
		}
	}
}
