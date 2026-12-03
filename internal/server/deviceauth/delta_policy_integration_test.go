//go:build integration && linux

package deviceauth_test

import (
	"errors"
	"github.com/crmf/crmf/internal/server/rawreceive"
	"github.com/google/uuid"
	"testing"
)

func TestDeltaPolicyEffectivePlanHistoryBoundaries(t *testing.T) {
	r := rawSetup(t)
	for _, months := range []int{1, 6, 12} {
		r.f.exec(t, `UPDATE core.plans SET history_months=$1 WHERE id=(SELECT plan_id FROM core.subscriptions WHERE tenant_id=$2)`, months, r.f.tenant)
		var from, before, today, tomorrow string
		e := r.f.admin.QueryRow(r.f.ctx, `SELECT d::date::text,(d::date-1)::text,(clock_timestamp() AT TIME ZONE 'America/Sao_Paulo')::date::text,((clock_timestamp() AT TIME ZONE 'America/Sao_Paulo')::date+1)::text FROM (SELECT date_trunc('month',clock_timestamp() AT TIME ZONE 'America/Sao_Paulo')-make_interval(months=>$1) AS d) s`, months).Scan(&from, &before, &today, &tomorrow)
		if e != nil {
			t.Fatal(e)
		}
		for _, day := range []string{from, before, today, tomorrow} {
			a := r.metadata(t, []byte("synthetic"))
			a.Version = 2
			a.Mode = "delta"
			a.RowCount = 0
			a.WindowFrom = day
			a.WindowTo = day
			_, e := r.service.Reserve(r.f.ctx, r.token, uuid.New(), encodedRaw(t, a))
			if day == before || day == tomorrow {
				if !errors.Is(e, rawreceive.ErrDenied) {
					t.Fatal(months, day, e)
				}
			} else if e != nil {
				t.Fatal(months, day, e)
			}
		}
	}
	a := r.metadata(t, []byte("synthetic"))
	a.Version = 2
	a.Mode = "snapshot"
	a.RowCount = 0
	if _, e := r.service.Reserve(r.f.ctx, r.token, uuid.New(), encodedRaw(t, a)); !errors.Is(e, rawreceive.ErrInvalid) {
		t.Fatal("snapshot", e)
	}
}
