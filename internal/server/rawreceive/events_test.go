package rawreceive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/deviceauth"
)

func TestEventResult(t *testing.T) {
	valid := regexp.MustCompile(`^[a-z0-9_]{1,40}$`)
	for _, tc := range []struct {
		err                   error
		detail, outcome, code string
	}{
		{nil, "", "ok", "ok"},
		{ErrInvalid, "", "refused", "invalid"},
		{deviceauth.ErrDenied, "", "refused", "denied"},
		{ErrDenied, "", "refused", "policy_denied"},
		{ErrConflict, "", "refused", "conflict"},
		{ErrNotFound, "", "refused", "not_found"},
		{ErrUncertain, "hash_mismatch", "refused", "hash_mismatch"},
		{ErrUncertain, "size_mismatch", "refused", "size_mismatch"},
		{ErrDenied, "window_invalid", "refused", "window_invalid"},
		{ErrDenied, "policy_denied", "refused", "policy_denied"},
		{ErrUncertain, "storage_uncertain", "error", "storage_uncertain"},
		{ErrUncertain, "", "error", "internal"},
		{ErrLimit, "", "error", "internal"},
		{errors.New("secret text"), "arbitrary input", "error", "internal"},
	} {
		t.Run(tc.code+tc.detail, func(t *testing.T) {
			err := tc.err
			if err != nil {
				err = fmt.Errorf("wrapped: %w", err)
			}
			outcome, code := eventResult(err, tc.detail)
			if outcome != tc.outcome || code != tc.code || !valid.MatchString(code) {
				t.Fatalf("got %s/%s, want %s/%s", outcome, code, tc.outcome, tc.code)
			}
		})
	}
}

type bodyReadError struct{}

func (bodyReadError) Read([]byte) (int, error) { return 0, errors.New("synthetic read failure") }

func TestObservedBody(t *testing.T) {
	digest := sha256.Sum256([]byte("right"))
	for _, tc := range []struct{ body, code string }{
		{"WRONG", "hash_mismatch"}, {"shor", "size_mismatch"}, {"longer", "size_mismatch"}, {"right", "storage_uncertain"},
	} {
		r := observeBody(strings.NewReader(tc.body))
		if _, err := io.Copy(io.Discard, io.LimitReader(r, 6)); err != nil {
			t.Fatal(err)
		}
		if got := r.code(context.Background(), 5, hex.EncodeToString(digest[:])); got != tc.code {
			t.Fatalf("body %q: %s", tc.body, got)
		}
	}
	r := observeBody(strings.NewReader("right"))
	// A storage failure before EOF must not be labeled a hash/size refusal.
	if got := r.code(context.Background(), 5, hex.EncodeToString(digest[:])); got != "storage_uncertain" {
		t.Fatal(got)
	}
	r = observeBody(io.MultiReader(strings.NewReader("bad"), bodyReadError{}))
	if _, err := io.Copy(io.Discard, r); err == nil {
		t.Fatal("reader failure not exercised")
	}
	if got := r.code(context.Background(), 5, hex.EncodeToString(digest[:])); got != "storage_uncertain" {
		t.Fatal("reader error misclassified as content mismatch", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := r.code(ctx, 5, hex.EncodeToString(digest[:])); got != "storage_uncertain" {
		t.Fatal(got)
	}
}
