//go:build windows

package managed

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func TestManagedProcessExitPreservesOriginalCustodyAndIntent(t *testing.T) {
	for _, phase := range []string{"initialized", "pair_attempted"} {
		t.Run(phase, func(t *testing.T) {
			parent := t.TempDir()
			nonce := uuid.NewString()
			marker := filepath.Join(parent, "fixture-owned.marker")
			if os.WriteFile(marker, []byte("CRMF/managed-crash-fixture/v1\n"+nonce), 0600) != nil {
				t.Fatal("fixture marker")
			}
			executable, e := os.Executable()
			if e != nil {
				t.Fatal(e)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, executable, "-test.run=^TestManagedCrashChild$")
			command.Env = append(os.Environ(), "CRMF_MANAGED_CRASH_PARENT="+parent, "CRMF_MANAGED_CRASH_NONCE="+nonce, "CRMF_MANAGED_CRASH_PHASE="+phase)
			output, e := command.Output()
			exit, ok := e.(*exec.ExitError)
			if !ok || exit.ExitCode() != 73 {
				t.Fatal("fixture exit not confirmed", e)
			}
			root := filepath.Join(parent, "installation")
			s, e := Open(context.Background(), root)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			state, e := s.Status(context.Background())
			if e != nil || state.Phase != phase {
				t.Fatal("durable phase lost")
			}
			key, pw, e := s.secrets()
			clear(pw)
			defer clear(key)
			if e != nil {
				t.Fatal(e)
			}
			hash := sha256.Sum256(key[32:])
			if string(bytes.TrimSpace(output)) != hex.EncodeToString(hash[:]) {
				t.Fatal("original key replaced across process exit")
			}
		})
	}
}
func TestManagedCrashChild(t *testing.T) {
	parent := os.Getenv("CRMF_MANAGED_CRASH_PARENT")
	if parent == "" {
		t.Skip("owned subprocess fixture only")
	}
	nonce := os.Getenv("CRMF_MANAGED_CRASH_NONCE")
	id, e := uuid.Parse(nonce)
	if e != nil || id == uuid.Nil || id.String() != nonce {
		t.Fatal("fixture ownership")
	}
	marker, e := os.ReadFile(filepath.Join(parent, "fixture-owned.marker"))
	if e != nil || string(marker) != "CRMF/managed-crash-fixture/v1\n"+nonce {
		t.Fatal("fixture ownership")
	}
	phase := os.Getenv("CRMF_MANAGED_CRASH_PHASE")
	if phase != "initialized" && phase != "pair_attempted" {
		t.Fatal("fixture phase")
	}
	profile, e := ReadProfile(strings.NewReader(profileJSON))
	if e != nil {
		t.Fatal(e)
	}
	s, e := Create(context.Background(), filepath.Join(parent, "installation"), profile, []byte("synthetic-crash-password"))
	if e != nil {
		t.Fatal(e)
	}
	if phase == "pair_attempted" && s.phase(context.Background(), "initialized", "pair_attempted", rawprotocol.Identity{}) != nil {
		t.Fatal("intent")
	}
	key, pw, e := s.secrets()
	clear(pw)
	if e != nil {
		t.Fatal(e)
	}
	hash := sha256.Sum256(key[32:])
	clear(key)
	fmt.Print(hex.EncodeToString(hash[:]))
	// Deliberately bypass Close/finalizers: process exit is not a power-loss test.
	os.Exit(73)
}
