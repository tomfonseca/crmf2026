package tenancy

import (
	"context"
	"errors"
	"github.com/crmf/crmf/internal/server/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"testing"
)

func TestStoreReadRequiresServerPrincipal(t *testing.T) {
	var m *Manager
	called := false
	err := m.ReadStore(context.Background(), uuid.New(), func(pgx.Tx) error { called = true; return nil })
	if !errors.Is(err, auth.ErrForbidden) || called {
		t.Fatal("anonymous store selector reached database")
	}
}
