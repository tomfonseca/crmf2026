package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"flag"
	"io"
	"os"
	"runtime"
	"time"

	"github.com/crmf/crmf/internal/agent/update"
	"github.com/google/uuid"
)

func managedAction(s string) bool {
	switch s {
	case "init", "status", "stage-release", "publish-release", "confirm-published", "prepare", "apply", "rollback", "reconcile":
		return true
	}
	return false
}
func updaterFile(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	raw, e := io.ReadAll(io.LimitReader(f, 4097))
	ce := f.Close()
	if e != nil {
		return nil, e
	}
	if ce != nil {
		return nil, ce
	}
	if len(raw) > 4096 {
		return nil, update.ErrUncertain
	}
	return raw, nil
}
func managedUpdate(ctx context.Context, action string, args []string, out io.Writer) int {
	fs := flag.NewFlagSet(action, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	state := fs.String("state", "", "")
	var profile, manifest, artifact, id *string
	if action == "init" {
		profile = fs.String("profile", "", "")
	}
	if action == "stage-release" {
		manifest = fs.String("manifest", "", "")
		artifact = fs.String("artifact", "", "")
	}
	if action == "publish-release" || action == "confirm-published" || action == "prepare" {
		id = fs.String("id", "", "")
	}
	if !managedAction(action) || fs.Parse(args) != nil || fs.NArg() != 0 || *state == "" {
		return 2
	}
	var target uuid.UUID
	if id != nil {
		var e error
		target, e = uuid.Parse(*id)
		if e != nil || target == uuid.Nil || target.String() != *id {
			return 2
		}
	}
	if profile != nil && *profile == "" || manifest != nil && (*manifest == "" || *artifact == "") {
		return 2
	}
	public, e := base64.RawURLEncoding.Strict().DecodeString(releasePublicKey)
	if e != nil || len(public) != ed25519.PublicKeySize || runtime.GOOS != "windows" {
		return 1
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	var r *update.Runtime
	if action == "init" {
		raw, err := updaterFile(*profile)
		if err != nil {
			return 1
		}
		var i update.Installation
		if json.Unmarshal(raw, &i) != nil {
			return 2
		}
		// Canonical field order/string forms, optional whitespace only. Rejects extra,
		// duplicate, null or case-aliased fields instead of silently normalizing them.
		encoded, err := json.Marshal(i)
		var compact bytes.Buffer
		if err != nil || json.Compact(&compact, raw) != nil || !bytes.Equal(encoded, compact.Bytes()) {
			return 2
		}
		r, e = update.CreateRuntime(ctx, *state, i, public)
	} else {
		r, e = update.OpenRuntime(ctx, *state, public)
	}
	if e != nil {
		return 1
	}
	var result bytes.Buffer
	encode := func(v any) int { return encodeUpdate(&result, v) }
	code := func() int {
		switch action {
		case "init":
			return encode(struct {
				Initialized bool `json:"initialized"`
			}{true})
		case "status":
			p, staged, err := r.Status(ctx)
			if err != nil {
				return 1
			}
			return encode(struct {
				Plan   update.Plan     `json:"plan"`
				Staged []update.Staged `json:"staged"`
			}{p, staged})
		case "stage-release":
			raw, err := updaterFile(*manifest)
			if err != nil {
				return 1
			}
			f, err := os.Open(*artifact)
			if err != nil {
				return 1
			}
			staged, err := r.Stage(ctx, raw, f)
			ce := f.Close()
			if err != nil || ce != nil {
				return 1
			}
			return encode(staged)
		case "publish-release", "confirm-published":
			if r.Publish(ctx, target, action == "confirm-published") != nil {
				return 1
			}
		case "prepare":
			p, err := r.Prepare(ctx, target)
			if err != nil {
				return 1
			}
			return encode(p)
		default:
			if r.Run(ctx, action) != nil {
				return 1
			}
		}
		return encode(struct {
			Confirmed bool `json:"confirmed"`
		}{true})
	}()
	if r.Close() != nil || code != 0 {
		return 1
	}
	n, err := out.Write(result.Bytes())
	if err != nil || n != result.Len() {
		return 1
	}
	return 0
}
func encodeUpdate(out io.Writer, v any) int {
	if json.NewEncoder(out).Encode(v) != nil {
		return 1
	}
	return 0
}
