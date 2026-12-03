package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"flag"
	"io"
	"os"
	"runtime"

	"github.com/crmf/crmf/internal/agent/release"
)

// Set ONLY by the trusted release build. Empty defaults disable admission.
// Public key is not a secret; there is intentionally no runtime override flag.
var releasePublicKey string

func verifyRelease(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("verify-release", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	manifest := fs.String("manifest", "", "")
	artifact := fs.String("artifact", "", "")
	current := fs.String("current", "", "")
	component := fs.String("component", "", "")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *manifest == "" || *artifact == "" || *current == "" || *component == "" {
		return 2
	}
	root, e := base64.RawURLEncoding.Strict().DecodeString(releasePublicKey)
	if e != nil || len(root) != ed25519.PublicKeySize {
		return 1
	}
	mf, e := os.Open(*manifest)
	if e != nil {
		return 1
	}
	b, e := io.ReadAll(io.LimitReader(mf, 4097))
	ce := mf.Close()
	if e != nil || ce != nil {
		return 1
	}
	f, e := os.Open(*artifact)
	if e != nil {
		return 1
	}
	m, e := release.Verify(b, f, root, *current, *component, runtime.GOARCH)
	ce = f.Close()
	if e != nil || ce != nil || release.Authenticode(*artifact) != nil {
		return 1
	}
	if json.NewEncoder(out).Encode(struct {
		Version      string `json:"version"`
		VerifiedOnly bool   `json:"verified_only"`
		Installed    bool   `json:"installed"`
	}{m.Version, true, false}) != nil {
		return 1
	}
	return 0
}
