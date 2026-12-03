package spool

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
)

func TestTransferProcessExitKeepsIntentWithoutClose(t *testing.T) {
	for _, state := range []string{"reserve_attempted", "upload_attempted", "raw_received"} {
		t.Run(state, func(t *testing.T) {
			s, root, sealed := transferLot(t)
			if e := s.Close(); e != nil {
				t.Fatal(e)
			}
			nonce := uuid.NewString()
			if e := os.WriteFile(filepath.Join(filepath.Dir(root), "transfer-exit.fixture"), []byte("CRMF/synthetic-transfer-exit/v1\n"+nonce), 0600); e != nil {
				t.Fatal(e)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestTransferExitHelper$")
			cmd.Env = append(os.Environ(), "CRMF_TRANSFER_EXIT_ROOT="+root, "CRMF_TRANSFER_EXIT_STATE="+state, "CRMF_TRANSFER_EXIT_NONCE="+nonce)
			if e := cmd.Run(); e != nil {
				t.Fatal("synthetic crash helper failed", e)
			}
			opened, e := Open(t.Context(), root, 4)
			if e != nil {
				t.Fatal(e)
			}
			defer opened.Close()
			records, e := opened.Transfers(t.Context())
			if e != nil || len(records) != 1 || records[0].State != state || records[0].LocalID != sealed.ID {
				t.Fatal("process exit lost committed intent", e)
			}
			if _, _, e = opened.ReadReady(t.Context(), sealed.ID); e != nil {
				t.Fatal("process exit damaged sealed capture", e)
			}
		})
	}
}
func TestTransferExitHelper(t *testing.T) {
	root := os.Getenv("CRMF_TRANSFER_EXIT_ROOT")
	if root == "" {
		t.Skip("synthetic subprocess only")
	}
	state := os.Getenv("CRMF_TRANSFER_EXIT_STATE")
	marker, e := os.ReadFile(filepath.Join(filepath.Dir(root), "transfer-exit.fixture"))
	nonce := os.Getenv("CRMF_TRANSFER_EXIT_NONCE")
	if e != nil || len(nonce) != 36 || string(marker) != "CRMF/synthetic-transfer-exit/v1\n"+nonce {
		t.Fatal("refusing non-fixture transfer exit")
	}
	s, e := Open(t.Context(), root, 4)
	if e != nil {
		t.Fatal(e)
	}
	report, e := s.Inspect(t.Context())
	if e != nil || len(report.Lots) != 1 {
		t.Fatal("synthetic source unavailable", e)
	}
	r, e := s.PrepareTransfer(t.Context(), report.Lots[0].ID, transferTarget(), "hot", "synthetic-raw-1")
	if e != nil {
		t.Fatal(e)
	}
	r, e = s.AdvanceTransfer(t.Context(), r, "reserve_attempted", uuid.Nil)
	if e != nil {
		t.Fatal(e)
	}
	if state != "reserve_attempted" {
		r, e = s.AdvanceTransfer(t.Context(), r, "reserved", uuid.New())
		if e != nil {
			t.Fatal(e)
		}
		r, e = s.AdvanceTransfer(t.Context(), r, "upload_attempted", r.BatchID)
		if e != nil {
			t.Fatal(e)
		}
		if state == "raw_received" {
			if _, e = s.AdvanceTransfer(t.Context(), r, "raw_received", r.BatchID); e != nil {
				t.Fatal(e)
			}
		}
	}
	os.Exit(0) // no Close/defer: OS releases the lease, SQLite commit must stand.
}
