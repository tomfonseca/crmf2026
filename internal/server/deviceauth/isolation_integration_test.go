//go:build integration && linux

package deviceauth_test

import (
	"crypto/ed25519"
	"errors"
	"testing"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/deviceproof"
)

func TestDevicePublicKeyCannotBeAdoptedByAnotherTenant(t *testing.T) {
	first := setup(t)
	original := first.pair(t)
	access := first.access(t, original)
	other := setup(t)
	_, err := other.service.Pair(other.ctx, other.ip, other.code, first.public, ed25519.Sign(first.private, deviceproof.PairMessage(other.code, first.public)))
	if !errors.Is(err, deviceauth.ErrDenied) {
		t.Fatal("registered key adopted across tenants", err)
	}
	if _, err = first.service.Authenticate(first.ctx, access.Token); err != nil {
		t.Fatal("foreign enrollment revoked original identity", err)
	}
	var count int
	if err = other.admin.QueryRow(other.ctx, "SELECT count(*) FROM core.devices WHERE tenant_id=$1", other.tenant).Scan(&count); err != nil || count != 0 {
		t.Fatal("foreign enrollment left a device", err)
	}
}
