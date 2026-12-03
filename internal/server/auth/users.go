package auth

import (
	"context"
	"encoding/json"
	"time"

	authdb "github.com/crmf/crmf/internal/server/db/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// NetworkUser contains only the directory projection, never credential state.
type NetworkUser struct {
	ID        uuid.UUID          `json:"id"`
	Email     string             `json:"email"`
	Name      string             `json:"name"`
	Status    string             `json:"status"`
	CreatedAt time.Time          `json:"created_at"`
	Grants    []NetworkUserGrant `json:"grants"`
}
type NetworkUserGrant struct {
	Role       string     `json:"role"`
	StoreID    *uuid.UUID `json:"store_id,omitempty"`
	SellerCode *string    `json:"seller_code,omitempty"`
}
type NetworkUserPage struct {
	Items []NetworkUser `json:"items"`
	Next  *uuid.UUID    `json:"next_cursor,omitempty"`
}

// NetworkUsers derives the tenant exclusively from the current cookie owner.
// Managers/employees and platform sessions cannot enumerate customer identities.
func (e *Engine) NetworkUsers(ctx context.Context, token string, after uuid.UUID) (NetworkUserPage, error) {
	a, err := e.lockAccount(ctx, token, Tenant)
	if err != nil {
		return NetworkUserPage{}, err
	}
	defer func() { _ = a.tx.Rollback(ctx) }()
	grants, err := a.q.SessionGrants(ctx, a.user.ID)
	if err != nil {
		return NetworkUserPage{}, storageError(ctx)
	}
	var tenant pgtype.UUID
	for _, g := range grants {
		if g.Role == "network_admin" {
			tenant = g.TenantID
		}
	}
	if !tenant.Valid {
		return NetworkUserPage{}, ErrForbidden
	}
	rows, err := a.q.ListNetworkUsers(ctx, authdb.ListNetworkUsersParams{TenantID: tenant, AfterID: pgtype.UUID{Bytes: after, Valid: after != uuid.Nil}})
	if err != nil {
		return NetworkUserPage{}, storageError(ctx)
	}
	page := NetworkUserPage{Items: make([]NetworkUser, 0, min(100, len(rows)))}
	for _, r := range rows[:min(100, len(rows))] {
		u := NetworkUser{ID: uuid.UUID(r.ID.Bytes), Email: r.Email, Name: r.Name, Status: r.Status, CreatedAt: r.CreatedAt.Time}
		if err = json.Unmarshal(r.Grants, &u.Grants); err != nil || len(u.Grants) == 0 {
			return NetworkUserPage{}, ErrUnavailable
		}
		page.Items = append(page.Items, u)
	}
	if len(rows) > 100 {
		id := page.Items[len(page.Items)-1].ID
		page.Next = &id
	}
	if err = a.tx.Commit(ctx); err != nil {
		return NetworkUserPage{}, storageError(ctx)
	}
	return page, nil
}
