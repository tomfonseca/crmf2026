//go:build integration && linux

package deviceauth_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestSourceBindingConcurrentDirectInsertsKeepOneStoreForever(t *testing.T) {
	f := setup(t)
	original := reserveInstaller(t, f, nil)
	f.exec(t, `UPDATE core.device_enrollments SET status='cancelled' WHERE id=$1`, original)
	other := uuid.New()
	f.exec(t, `INSERT INTO core.stores(id,tenant_id,code,name,status,cnpj) VALUES($1,$2,'other','Synthetic other','active','00000000000272')`, other, f.tenant)
	type attempt struct{ store, pair, device uuid.UUID }
	attempts := []attempt{{f.store, uuid.New(), uuid.New()}, {other, uuid.New(), uuid.New()}}
	for i, a := range attempts {
		hash := make([]byte, 32)
		hash[0] = byte(i + 1)
		// Include random bytes so this test remains independently repeatable.
		copy(hash[1:], a.pair[:])
		f.exec(t, `INSERT INTO core.pairing_codes(id,code_hash,store_id,expires_at) VALUES($1,$2,$3,clock_timestamp()+interval '1 hour')`, a.pair, hash, a.store)
	}
	results := make(chan error, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, a := range attempts {
		wg.Go(func() {
			<-start
			_, err := f.core.Exec(f.ctx, `INSERT INTO core.device_enrollments(id,tenant_id,store_id,pairing_id,name,status,created_by,source_store) SELECT $1,tenant_id,$2,$3,'Synthetic race','cancelled',created_by,88 FROM core.device_enrollments WHERE id=$4`, a.device, a.store, a.pair, original)
			results <- err
		})
	}
	close(start)
	wg.Wait()
	close(results)
	successes, conflicts := 0, 0
	for err := range results {
		if err == nil {
			successes++
			continue
		}
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23514" || pg.ConstraintName != "device_source_binding_store_match" {
			t.Fatal("unexpected concurrent insert failure", err)
		}
		conflicts++
	}
	if successes != 1 || conflicts != 1 {
		t.Fatal("source race did not pick exactly one store", successes, conflicts)
	}
	var owner uuid.UUID
	if err := f.core.QueryRow(f.ctx, `SELECT store_id FROM core.device_source_bindings WHERE tenant_id=$1 AND source_store=88`, f.tenant).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	f.exec(t, `DELETE FROM core.device_enrollments WHERE tenant_id=$1 AND source_store=88`, f.tenant)
	for _, a := range attempts {
		if a.store == owner {
			continue
		}
		_, err := f.core.Exec(f.ctx, `INSERT INTO core.device_enrollments(id,tenant_id,store_id,pairing_id,name,status,created_by,source_store) SELECT $1,tenant_id,$2,$3,'Synthetic reassignment','cancelled',created_by,88 FROM core.device_enrollments WHERE id=$4`, uuid.New(), a.store, a.pair, original)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.ConstraintName != "device_source_binding_store_match" {
			t.Fatal("erased enrollment permitted reassignment", err)
		}
	}
}
