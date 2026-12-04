package app

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestDeviceEnrollmentInsertErrorOnlyMapsSourceOwnershipConflict(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"binding", &pgconn.PgError{Code: "23514", ConstraintName: "device_source_binding_store_match"}, ErrDeviceEnrollmentConflict},
		{"wrapped binding", fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23514", ConstraintName: "device_source_binding_store_match"}), ErrDeviceEnrollmentConflict},
		{"other check", &pgconn.PgError{Code: "23514", ConstraintName: "device_enrollments_check"}, ErrStoreUnavailable},
		{"other code", &pgconn.PgError{Code: "23505", ConstraintName: "device_source_binding_store_match"}, ErrStoreUnavailable},
		{"unique", &pgconn.PgError{Code: "23505", ConstraintName: "one_pending_enrollment_per_store"}, ErrStoreUnavailable},
		{"permission", &pgconn.PgError{Code: "42501"}, ErrStoreUnavailable},
		{"connection", errors.New("connection closed"), ErrStoreUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := deviceEnrollmentInsertError(tc.err); !errors.Is(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
