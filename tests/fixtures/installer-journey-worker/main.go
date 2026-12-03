// Explicit unsigned TEST fixture. Never imports journey executor/bootstrap/SCM.
// Exercises production framed stdin/EOF and output codec only; no install effects.
package main

import (
	"context"
	"encoding/json"
	"github.com/crmf/crmf/internal/installer/journeywire"
	"os"
	"time"
)

func main() {
	if len(os.Args) != 4 || os.Args[1] != "bootstrap-journey-step" || os.Args[2] != "--package" {
		os.Exit(2)
	}
	var fixture struct {
		DelayMS int `json:"delay_ms"`
	}
	raw, e := os.ReadFile(os.Args[3])
	if e != nil || json.Unmarshal(raw, &fixture) != nil {
		os.Exit(3)
	}
	if os.Getenv("CRMF_JOURNEY_INHERITANCE_PROBE") != "" || os.Getenv("COMPLUS_JOURNEY_PROBE") != "" {
		os.Exit(4)
	}
	request, secret, e := journeywire.Read(os.Stdin)
	defer clear(secret)
	if e != nil {
		os.Exit(5)
	}
	if request.Operation.SecretPurpose() != 0 && string(secret) != "ABCD2345" {
		os.Exit(6)
	}
	select {
	case <-time.After(time.Duration(fixture.DelayMS) * time.Millisecond):
	case <-context.Background().Done():
	}
	if journeywire.Write(os.Stdout, journeywire.Snapshot{Protocol: journeywire.Protocol, Phase: "Code", Next: journeywire.Prevalidate, OriginalActorsQuiescent: true}) != nil {
		os.Exit(7)
	}
}
