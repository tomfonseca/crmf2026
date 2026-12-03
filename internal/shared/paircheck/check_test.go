package paircheck_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
	"github.com/crmf/crmf/internal/shared/paircheck"
)

type unavailableAPI struct{ challenges, confirmations int }

func (a *unavailableAPI) ChallengePairStateWithResponse(context.Context, ingestcontract.PairStateChallengeInput, ...ingestcontract.RequestEditorFn) (*ingestcontract.ChallengePairStateResponse, error) {
	a.challenges++
	return nil, errors.New("synthetic backend detail must not propagate")
}
func (a *unavailableAPI) ConfirmPairStateWithResponse(context.Context, ingestcontract.PairStateConfirmInput, ...ingestcontract.RequestEditorFn) (*ingestcontract.ConfirmPairStateResponse, error) {
	a.confirmations++
	return nil, errors.New("unexpected confirmation")
}
func TestConfirmPreservesOriginalKeyAndNeverRetriesFailure(t *testing.T) {
	_, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	original := bytes.Clone(key)
	api := &unavailableAPI{}
	got, e := paircheck.Confirm(context.Background(), api, key)
	if e != paircheck.ErrUnconfirmed || got != (paircheck.Binding{}) || api.challenges != 1 || api.confirmations != 0 {
		t.Fatal("failed check retried, leaked detail or confirmed")
	}
	if !bytes.Equal(key, original) {
		t.Fatal("original key mutated")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = paircheck.Confirm(ctx, api, key); e != paircheck.ErrUnconfirmed || api.challenges != 1 {
		t.Fatal("canceled check started network")
	}
	key[63] ^= 1
	if _, e = paircheck.Confirm(context.Background(), api, key); e != paircheck.ErrUnconfirmed || api.challenges != 1 {
		t.Fatal("inconsistent key accepted/repaired")
	}
}
