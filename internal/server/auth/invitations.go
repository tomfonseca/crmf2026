package auth

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	authdb "github.com/crmf/crmf/internal/server/db/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrInviteInput = errors.New("invalid invitation")
var ErrInviteConflict = errors.New("invitation conflicts with current identity state")
var ErrUserQuota = errors.New("user plan limit reached")

// UserQuotaResolver is trusted application policy, run on the SAME locked
// transaction. No HTTP quota/tenant claims are accepted as policy.
type UserQuotaResolver func(context.Context, pgx.Tx) (int, bool, error)
type Invitations struct {
	engine *Engine
	quota  UserQuotaResolver
}
type InviteInput struct {
	Email  string             `json:"email"`
	Name   string             `json:"name"`
	Grants []NetworkUserGrant `json:"grants"`
}
type InviteReceipt struct {
	UserID         uuid.UUID `json:"user_id"`
	ExpiresAt      time.Time `json:"expires_at"`
	DeliveryStatus string    `json:"delivery_status"`
}

func NewLocalInvitations(e *Engine, quota UserQuotaResolver, development bool) (*Invitations, error) {
	if e == nil || quota == nil || !development {
		return nil, ErrUnavailable
	}
	return &Invitations{e, quota}, nil
}
func validateInvite(in InviteInput) error {
	if ValidateUserIdentity(in.Email, in.Name) != nil || len(in.Grants) == 0 || len(in.Grants) > 100 {
		return ErrInviteInput
	}
	seen := map[uuid.UUID]bool{}
	for _, g := range in.Grants {
		var store uuid.UUID
		if g.StoreID != nil {
			store = *g.StoreID
		}
		if seen[store] {
			return ErrInviteInput
		}
		seen[store] = true
		if g.Role != in.Grants[0].Role {
			return ErrInviteInput
		}
		switch g.Role {
		case "network_admin":
			if len(in.Grants) != 1 || g.StoreID != nil || g.SellerCode != nil {
				return ErrInviteInput
			}
		case "store_manager":
			if store == uuid.Nil || g.SellerCode != nil {
				return ErrInviteInput
			}
		case "employee":
			if store == uuid.Nil || g.SellerCode == nil || strings.TrimSpace(*g.SellerCode) == "" || len(*g.SellerCode) > 128 || !utf8.ValidString(*g.SellerCode) {
				return ErrInviteInput
			}
			for _, r := range *g.SellerCode {
				if unicode.IsControl(r) {
					return ErrInviteInput
				}
			}
		default:
			return ErrInviteInput
		}
	}
	return nil
}
func (s *Invitations) Create(ctx context.Context, token string, in InviteInput) (InviteReceipt, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Name = strings.TrimSpace(in.Name)
	if validateInvite(in) != nil || !disposableRecoveryRecipient(in.Email) {
		return InviteReceipt{}, ErrInviteInput
	}
	// Preauthorization is committed before tenant locks; authorization is checked
	// again under the actor identity/session locks below. Lock order matches store
	// admissions: tenant -> subscription/plan -> identity -> session.
	ctx, err := s.engine.Authenticate(ctx, token, Tenant)
	if err != nil {
		return InviteReceipt{}, err
	}
	principal, _ := Principal(ctx)
	if !networkAdministrator(principal) {
		return InviteReceipt{}, ErrForbidden
	}
	tx, err := s.engine.sessions.pool.Begin(ctx)
	if err != nil {
		return InviteReceipt{}, storageError(ctx)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := authdb.New(tx)
	tenant := pgtype.UUID{Bytes: principal.TenantID(), Valid: true}
	allowed, err := q.LockUserAdmission(ctx, tenant)
	if err != nil {
		return InviteReceipt{}, storageError(ctx)
	}
	if !allowed {
		return InviteReceipt{}, ErrSuspended
	}
	a, err := s.engine.lockAccountInTx(ctx, tx, token, Tenant)
	if err != nil {
		return InviteReceipt{}, err
	}
	enrolled, err := q.AccountHasPasskey(ctx, authdb.AccountHasPasskeyParams{UserID: a.user.ID, Realm: string(Tenant)})
	if err != nil {
		return InviteReceipt{}, storageError(ctx)
	}
	live, err := readScope(ctx, q, a.user.ID, Tenant, a.session.MfaVerified, enrolled)
	if err != nil {
		return InviteReceipt{}, err
	}
	if live.TenantID() != principal.TenantID() || !networkAdministrator(live) {
		return InviteReceipt{}, ErrForbidden
	}
	ctx = context.WithValue(ctx, principalKey{}, live)
	maxUsers, bounded, err := s.quota(ctx, tx)
	if err != nil {
		return InviteReceipt{}, err
	}
	count, err := q.CountNetworkUsers(ctx, tenant)
	if err != nil {
		return InviteReceipt{}, storageError(ctx)
	}
	if bounded && (maxUsers <= 0 || count >= int64(maxUsers)) {
		return InviteReceipt{}, ErrUserQuota
	}
	for _, g := range in.Grants {
		if g.StoreID != nil {
			allowed, err = q.InvitationStoreAllowed(ctx, authdb.InvitationStoreAllowedParams{ID: pgtype.UUID{Bytes: *g.StoreID, Valid: true}, TenantID: tenant})
			if err != nil {
				return InviteReceipt{}, storageError(ctx)
			}
			if !allowed {
				return InviteReceipt{}, ErrInviteInput
			}
		}
	}
	return s.insert(ctx, tx, q, a.user.ID, tenant, in)
}
func networkAdministrator(p Scope) bool {
	if p.Realm() != Tenant || p.TenantID() == uuid.Nil {
		return false
	}
	for _, g := range p.Grants() {
		if g.Role == "network_admin" {
			return true
		}
	}
	return false
}
func (s *Invitations) insert(ctx context.Context, tx pgx.Tx, q *authdb.Queries, actor, tenant pgtype.UUID, in InviteInput) (InviteReceipt, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return InviteReceipt{}, ErrUnavailable
	}
	user := pgtype.UUID{Bytes: id, Valid: true}
	if err = q.InsertInvitedUser(ctx, authdb.InsertInvitedUserParams{ID: user, Column2: in.Email, Name: in.Name}); err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return InviteReceipt{}, ErrInviteConflict
		}
		return InviteReceipt{}, storageError(ctx)
	}
	for _, g := range in.Grants {
		grant, err := uuid.NewV7()
		if err != nil {
			return InviteReceipt{}, ErrUnavailable
		}
		var store pgtype.UUID
		var seller pgtype.Text
		if g.StoreID != nil {
			store = pgtype.UUID{Bytes: *g.StoreID, Valid: true}
		}
		if g.SellerCode != nil {
			seller = pgtype.Text{String: *g.SellerCode, Valid: true}
		}
		if err = q.InsertInvitedGrant(ctx, authdb.InsertInvitedGrantParams{ID: pgtype.UUID{Bytes: grant, Valid: true}, UserID: user, Role: g.Role, TenantID: tenant, StoreID: store, SellerCode: seller}); err != nil {
			return InviteReceipt{}, storageError(ctx)
		}
	}
	raw, hash, err := newToken()
	if err != nil {
		return InviteReceipt{}, ErrUnavailable
	}
	expires, err := q.InsertInviteToken(ctx, authdb.InsertInviteTokenParams{TokenHash: hash, UserID: user, Realm: resetRealm(Tenant)})
	if err != nil {
		return InviteReceipt{}, storageError(ctx)
	}
	delivery, err := uuid.NewV7()
	if err != nil {
		return InviteReceipt{}, ErrUnavailable
	}
	payload, err := json.Marshal(struct{ To, Token string }{in.Email, raw})
	if err != nil {
		return InviteReceipt{}, ErrUnavailable
	}
	sealed, err := sealSecret(s.engine.secrets, delivery, "invitation-delivery:tenant", string(payload))
	clear(payload)
	if err != nil {
		return InviteReceipt{}, ErrUnavailable
	}
	if err = q.InsertInvitationDelivery(ctx, authdb.InsertInvitationDeliveryParams{ID: pgtype.UUID{Bytes: delivery, Valid: true}, UserID: user, TenantID: tenant, Realm: string(Tenant), CustodyID: s.engine.recoveryIndex("invitation-custody", ""), PayloadEnc: sealed}); err != nil {
		return InviteReceipt{}, storageError(ctx)
	}
	if err = q.AuditInvitation(ctx, authdb.AuditInvitationParams{ActorUserID: actor, TenantID: tenant, Target: pgtype.Text{String: id.String(), Valid: true}, Realm: string(Tenant)}); err != nil {
		return InviteReceipt{}, storageError(ctx)
	}
	if err = tx.Commit(ctx); err != nil {
		return InviteReceipt{}, storageError(ctx)
	}
	return InviteReceipt{UserID: id, ExpiresAt: expires.Time, DeliveryStatus: "pending"}, nil
}
