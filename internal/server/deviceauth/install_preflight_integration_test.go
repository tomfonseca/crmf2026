//go:build integration && linux

package deviceauth_test

import (
	"crypto/sha256"
	"testing"

	"github.com/crmf/crmf/internal/shared/paircode"
	"github.com/google/uuid"
)

func reserveInstaller(t *testing.T, f *fixture, source any) uuid.UUID {
	t.Helper()
	device, user := uuid.New(), uuid.New()
	hash := sha256.Sum256([]byte(f.code))
	f.exec(t, `INSERT INTO auth.users(id,email,name,status) VALUES($1,$2,'Synthetic installer operator','active')`, user, user.String()+"@synthetic.invalid")
	f.exec(t, `INSERT INTO core.device_enrollments(id,store_id,tenant_id,name,pairing_id,created_by,source_store) SELECT $1,$2,$3,'Synthetic installer',id,$4,$5 FROM core.pairing_codes WHERE code_hash=$6`, device, f.store, f.tenant, user, source, hash[:])
	return device
}
func TestInstallationPrevalidationDoesNotConsumeOrPair(t *testing.T) {
	f := setup(t)
	reserved := reserveInstaller(t, f, 4)
	for i := 0; i < 2; i++ {
		d, e := f.service.PrevalidateInstallation(f.ctx, f.ip, f.code)
		if e != nil || !d.Valid() || d.DeviceID != reserved || d.StoreID != f.store || d.TenantID != f.tenant || d.SourceStore != 4 {
			t.Fatal("prevalidation did not preserve the reserved binding", e)
		}
	}
	var used bool
	var count int
	hash := sha256.Sum256([]byte(f.code))
	if f.core.QueryRow(f.ctx, `SELECT used_at IS NOT NULL FROM core.pairing_codes WHERE code_hash=$1`, hash[:]).Scan(&used) != nil || used {
		t.Fatal("prevalidation consumed code")
	}
	if f.core.QueryRow(f.ctx, `SELECT count(*) FROM core.devices WHERE store_id=$1`, f.store).Scan(&count) != nil || count != 0 {
		t.Fatal("prevalidation created identity")
	}
	if p := f.pair(t); p.DeviceID() != reserved {
		t.Fatal("pairing did not keep prevalidated device")
	}
	if _, e := f.service.PrevalidateInstallation(f.ctx, f.ip, f.code); e == nil {
		t.Fatal("consumed code still valid")
	}
}
func TestInstallationPrevalidationDoesNotInferSourceStore(t *testing.T) {
	f := setup(t)
	reserveInstaller(t, f, nil)
	if _, e := f.service.PrevalidateInstallation(f.ctx, f.ip, f.code); e == nil {
		t.Fatal("legacy reservation silently assigned an ERP branch")
	}
}
func TestInstallationPrevalidationRejectsExpiredOrCancelled(t *testing.T) {
	for _, state := range []string{"expired", "cancelled"} {
		t.Run(state, func(t *testing.T) {
			f := setup(t)
			if state == "expired" {
				code, e := paircode.New()
				if e != nil {
					t.Fatal(e)
				}
				f.code = code
				hash := sha256.Sum256([]byte(code))
				f.exec(t, `INSERT INTO core.pairing_codes(code_hash,store_id,store_version,created_at,expires_at) SELECT $1,id,version,clock_timestamp()-interval '73 hours',clock_timestamp()-interval '1 hour' FROM core.stores WHERE id=$2`, hash[:], f.store)
			}
			reserved := reserveInstaller(t, f, 4)
			if state == "cancelled" {
				f.exec(t, `UPDATE core.device_enrollments SET status='cancelled' WHERE id=$1`, reserved)
			}
			if _, e := f.service.PrevalidateInstallation(f.ctx, f.ip, f.code); e == nil {
				t.Fatal("terminal proof accepted")
			}
		})
	}
}
