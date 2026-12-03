// Public-plan canonicality fixture only. No installation, native custody,
// publisher bypass, SCM, ERP, pairing or protected-state access.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"testing/fstest"

	"github.com/crmf/crmf/internal/installer/journey"
	"github.com/crmf/crmf/internal/setupbundle"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--bundle-golden" {
		golden()
		return
	}
	if len(os.Args) != 1 {
		os.Exit(5)
	}
	body, err := io.ReadAll(io.LimitReader(os.Stdin, 8193))
	if err != nil || len(body) > 8192 {
		os.Exit(1)
	}
	var plan journey.Config
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&plan) != nil || !plan.Valid() {
		os.Exit(2)
	}
	if decoder.Decode(new(any)) != io.EOF {
		os.Exit(3)
	}
	canonical, err := json.Marshal(plan)
	if err != nil || !bytes.Equal(body, canonical) {
		os.Exit(4)
	}
	_, _ = os.Stdout.WriteString("canonical-public-plan/v1\n")
}

func golden() {
	source := fstest.MapFS{}
	var pins []setupbundle.Entry
	for i, name := range setupbundle.Names() {
		data := bytes.Repeat([]byte("a"), i+1)
		hash := sha256.Sum256(data)
		source[name] = &fstest.MapFile{Data: data}
		pins = append(pins, setupbundle.Entry{Name: name, Size: int64(len(data)), SHA256: hex.EncodeToString(hash[:])})
	}
	report, err := setupbundle.Verify(source, pins)
	if err != nil {
		os.Exit(6)
	}
	if json.NewEncoder(os.Stdout).Encode(report) != nil {
		os.Exit(7)
	}
}
