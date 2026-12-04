//go:build integration && linux

package deviceauth_test

import "testing"

func TestColdQueueRuntimeLeastPrivilege(t *testing.T) {
	f := setup(t) // Runs every control migration, including 00040 then 00041.
	for _, table := range []string{"cold_generations", "cold_parts", "cold_reception_events", "cold_reception_attempts"} {
		for _, privilege := range []string{"SELECT", "INSERT", "UPDATE", "DELETE", "TRUNCATE"} {
			want := privilege == "SELECT" || privilege == "INSERT" || privilege == "UPDATE" && (table == "cold_generations" || table == "cold_reception_attempts")
			var got bool
			if e := f.core.QueryRow(f.ctx, `SELECT has_table_privilege(current_user,$1,$2)`, "core."+table, privilege).Scan(&got); e != nil || got != want {
				t.Fatalf("runtime %s %s=%t want=%t err=%v", table, privilege, got, want, e)
			}
		}
	}
	var sequence bool
	if e := f.core.QueryRow(f.ctx, `SELECT has_sequence_privilege(current_user,'core.cold_reception_events_id_seq','USAGE')`).Scan(&sequence); e != nil || !sequence {
		t.Fatal("missing event identity privilege", e)
	}
}
