package deviceauth

import (
	"context"
	"github.com/crmf/crmf/internal/devicesigning"
	"github.com/crmf/crmf/internal/server/config"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPinnedSigner is an explicit production capability, not endpoint activation.
func NewPinnedSigner(ctx context.Context, pool *pgxpool.Pool, c config.DeviceSigning) (*Signer, error) {
	if pool == nil {
		return nil, ErrUnavailable
	}
	key, e := devicesigning.LoadRuntime(ctx, pool, c)
	if e != nil {
		return nil, ErrUnavailable
	}
	defer clear(key)
	version, e := uuid.Parse(c.Version)
	if e != nil {
		return nil, ErrUnavailable
	}
	return NewSigner(key, version)
}
