package auth

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"strings"
	"time"

	authdb "github.com/crmf/crmf/internal/server/db/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrFirstAdminProof = errors.New("first administrator proof unavailable")
var ErrRecentMFA = errors.New("recent platform MFA login required")

type FirstAdminQuota func(context.Context, pgx.Tx, uuid.UUID) (int, bool, error)
type FirstAdmins struct {
	engine *Engine
	quota  FirstAdminQuota
}
type FirstAdminInput struct {
	Email            string `json:"email"`
	Name             string `json:"name"`
	ExpectedRevision int32  `json:"expected_revision"`
}
type FirstAdminState struct {
	State    string `json:"state"`
	Revision int32  `json:"revision"`
}
type FirstAdminReceipt struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	Revision  int32     `json:"revision"`
}

func NewFirstAdmins(e *Engine, quota FirstAdminQuota) (*FirstAdmins, error) {
	if e == nil || quota == nil {
		return nil, ErrUnavailable
	}
	return &FirstAdmins{e, quota}, nil
}
func platformAdministrator(p Scope) bool {
	if p.Realm() != Platform {
		return false
	}
	for _, g := range p.Grants() {
		if g.Role == "platform_admin" {
			return true
		}
	}
	return false
}
func firstAdminUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: id != uuid.Nil} }

func (s *FirstAdmins) actor(ctx context.Context, tx pgx.Tx, token string, recent bool) (*accountLock, error) {
	a, err := s.engine.lockAccountInTx(ctx, tx, token, Platform)
	if err != nil {
		return nil, err
	}
	grants, err := a.q.SessionGrants(ctx, a.user.ID)
	if err != nil {
		return nil, storageError(ctx)
	}
	allowed := false
	for _, g := range grants {
		allowed = allowed || g.Role == "platform_admin"
	}
	if !allowed {
		return nil, ErrForbidden
	}
	// CreatedAt is the session issued AFTER the real MFA ceremony, not last_seen_at.
	now := s.engine.sessions.now().UTC()
	if recent && (!a.session.MfaVerified || !a.session.CreatedAt.Valid || a.session.CreatedAt.Time.After(now) || now.Sub(a.session.CreatedAt.Time) > 15*time.Minute) {
		return nil, ErrRecentMFA
	}
	return a, nil
}
func (s *FirstAdmins) State(ctx context.Context, token string, tenant uuid.UUID) (FirstAdminState, error) {
	if _, err := tokenHash(token); err != nil {
		return FirstAdminState{}, ErrUnauthenticated
	}
	if tenant == uuid.Nil {
		return FirstAdminState{}, ErrInviteInput
	}
	tx, err := s.engine.sessions.pool.Begin(ctx)
	if err != nil {
		return FirstAdminState{}, storageError(ctx)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	a, err := s.actor(ctx, tx, token, false)
	if err != nil {
		return FirstAdminState{}, err
	}
	row, err := a.q.FirstAdminAdmission(ctx, firstAdminUUID(tenant))
	state := FirstAdminState{State: "not_issued"}
	if err == nil {
		state.Revision = row.Revision
		state.State = "pending"
		if row.ConsumedAt.Valid {
			state.State = "accepted"
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return FirstAdminState{}, storageError(ctx)
	}
	if err = tx.Commit(ctx); err != nil {
		return FirstAdminState{}, storageError(ctx)
	}
	return state, nil
}

// lockPolicy precedes identity/session/proof locks, including during acceptance.
func (s *FirstAdmins) lockPolicy(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) (int, bool, error) {
	q := authdb.New(tx)
	allowed, err := q.LockUserAdmission(ctx, firstAdminUUID(tenant))
	if err != nil {
		return 0, false, storageError(ctx)
	}
	if !allowed {
		return 0, false, ErrSuspended
	}
	ready, err := q.FirstAdminTenantReady(ctx, firstAdminUUID(tenant))
	if err != nil {
		return 0, false, storageError(ctx)
	}
	if !ready {
		return 0, false, ErrSuspended
	}
	return s.quota(ctx, tx, tenant)
}
func (s *FirstAdmins) Issue(ctx context.Context, token string, tenant uuid.UUID, in FirstAdminInput) (FirstAdminReceipt, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Name = strings.TrimSpace(in.Name)
	if tenant == uuid.Nil || in.ExpectedRevision < 0 || in.ExpectedRevision == 2147483647 || ValidateUserIdentity(in.Email, in.Name) != nil {
		return FirstAdminReceipt{}, ErrInviteInput
	}
	authorized, err := s.engine.Authenticate(ctx, token, Platform)
	if err != nil {
		return FirstAdminReceipt{}, err
	}
	p, _ := Principal(authorized)
	if !platformAdministrator(p) {
		return FirstAdminReceipt{}, ErrForbidden
	}
	tx, err := s.engine.sessions.pool.Begin(ctx)
	if err != nil {
		return FirstAdminReceipt{}, storageError(ctx)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	maxUsers, bounded, err := s.lockPolicy(ctx, tx, tenant)
	if err != nil {
		return FirstAdminReceipt{}, err
	}
	a, err := s.actor(ctx, tx, token, true)
	if err != nil {
		return FirstAdminReceipt{}, err
	}
	q := a.q
	tid := firstAdminUUID(tenant)
	row, err := q.FirstAdminAdmission(ctx, tid)
	exists := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return FirstAdminReceipt{}, storageError(ctx)
	}
	count, err := q.CountNetworkUsers(ctx, tid)
	if err != nil {
		return FirstAdminReceipt{}, storageError(ctx)
	}
	if bounded && (maxUsers <= 0 || count > int64(maxUsers) || (!exists && count >= int64(maxUsers))) {
		return FirstAdminReceipt{}, ErrUserQuota
	}
	if (!exists && (in.ExpectedRevision != 0 || count != 0)) || (exists && (row.Revision != in.ExpectedRevision || row.ConsumedAt.Valid || row.Status != "invited" || row.Email != in.Email || row.Name != in.Name)) {
		return FirstAdminReceipt{}, ErrInviteConflict
	}
	raw, hash, err := newToken()
	if err != nil {
		return FirstAdminReceipt{}, ErrUnavailable
	}
	user := row.UserID
	if !exists {
		id, err := uuid.NewV7()
		if err != nil {
			return FirstAdminReceipt{}, ErrUnavailable
		}
		user = firstAdminUUID(id)
		if err = q.InsertInvitedUser(ctx, authdb.InsertInvitedUserParams{ID: user, Column2: in.Email, Name: in.Name}); err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "23505" {
				return FirstAdminReceipt{}, ErrInviteConflict
			}
			return FirstAdminReceipt{}, storageError(ctx)
		}
		grant, err := uuid.NewV7()
		if err != nil {
			return FirstAdminReceipt{}, ErrUnavailable
		}
		if err = q.InsertInvitedGrant(ctx, authdb.InsertInvitedGrantParams{ID: firstAdminUUID(grant), UserID: user, Role: "network_admin", TenantID: tid}); err != nil {
			return FirstAdminReceipt{}, storageError(ctx)
		}
		if err = q.InsertFirstAdminAdmission(ctx, authdb.InsertFirstAdminAdmissionParams{TenantID: tid, UserID: user, ProofHash: hash}); err != nil {
			return FirstAdminReceipt{}, storageError(ctx)
		}
	} else {
		identity, err := q.LockResetIdentity(ctx, user)
		if err != nil {
			return FirstAdminReceipt{}, storageError(ctx)
		}
		valid, err := q.FirstAdminGrantAllowed(ctx, authdb.FirstAdminGrantAllowedParams{UserID: user, TenantID: tid})
		if err != nil {
			return FirstAdminReceipt{}, storageError(ctx)
		}
		if !valid || identity.Status != "invited" || identity.PasswordHash.Valid {
			return FirstAdminReceipt{}, ErrInviteConflict
		}
		if err = q.RenewFirstAdminAdmission(ctx, authdb.RenewFirstAdminAdmissionParams{TenantID: tid, ProofHash: hash}); err != nil {
			return FirstAdminReceipt{}, storageError(ctx)
		}
	}
	updated, err := q.FirstAdminAdmission(ctx, tid)
	if err != nil {
		return FirstAdminReceipt{}, storageError(ctx)
	}
	if err = q.AuditFirstAdmin(ctx, authdb.AuditFirstAdminParams{ActorUserID: a.user.ID, TenantID: tid, Action: "auth.first_admin_issued", Target: pgtype.Text{String: uuid.UUID(user.Bytes).String(), Valid: true}}); err != nil {
		return FirstAdminReceipt{}, storageError(ctx)
	}
	if err = tx.Commit(ctx); err != nil {
		return FirstAdminReceipt{}, storageError(ctx)
	}
	// Raw proof is exposed ONLY in this authenticated, no-store response, once.
	return FirstAdminReceipt{Token: raw, ExpiresAt: updated.ExpiresAt.Time, Revision: updated.Revision}, nil
}
func (s *FirstAdmins) Accept(ctx context.Context, token, password string, ip netip.Addr) error {
	if err := s.engine.reserveAttempt(ctx, ip); err != nil {
		return err
	}
	hash, err := tokenHash(token)
	if err != nil {
		return ErrFirstAdminProof
	}
	tx, err := s.engine.sessions.pool.Begin(ctx)
	if err != nil {
		return storageError(ctx)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := authdb.New(tx)
	owner, err := q.FirstAdminProofOwner(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrFirstAdminProof
	}
	if err != nil {
		return storageError(ctx)
	}
	limit, bounded, err := s.lockPolicy(ctx, tx, uuid.UUID(owner.TenantID.Bytes))
	if err != nil {
		if errors.Is(err, ErrSuspended) {
			return ErrFirstAdminProof
		}
		return err
	}
	count, err := q.CountNetworkUsers(ctx, owner.TenantID)
	if err != nil {
		return storageError(ctx)
	}
	if bounded && (limit <= 0 || count > int64(limit)) {
		return ErrFirstAdminProof
	}
	identity, err := q.LockResetIdentity(ctx, owner.UserID)
	if err != nil {
		return storageError(ctx)
	}
	proof, err := q.LockFirstAdminAdmission(ctx, owner.TenantID)
	if err != nil {
		return storageError(ctx)
	}
	now, err := q.AuthDatabaseTime(ctx)
	if err != nil {
		return storageError(ctx)
	}
	valid, err := q.FirstAdminGrantAllowed(ctx, authdb.FirstAdminGrantAllowedParams{UserID: owner.UserID, TenantID: owner.TenantID})
	if err != nil {
		return storageError(ctx)
	}
	if !valid || !bytes.Equal(proof.ProofHash, hash) || identity.Status != "invited" || identity.PasswordHash.Valid || proof.ConsumedAt.Valid || !now.Time.Before(proof.ExpiresAt.Time) {
		return ErrFirstAdminProof
	}
	// Hash is checked again by the conditional consumption AFTER expensive Argon2.
	encoded, err := s.engine.passwords.Hash(ctx, password)
	if err != nil {
		return err
	}
	n, err := q.ConsumeFirstAdminAdmission(ctx, authdb.ConsumeFirstAdminAdmissionParams{TenantID: owner.TenantID, ProofHash: hash})
	if err != nil {
		return storageError(ctx)
	}
	if n != 1 {
		return ErrFirstAdminProof
	}
	n, err = q.ActivateFirstAdmin(ctx, authdb.ActivateFirstAdminParams{ID: owner.UserID, PasswordHash: pgtype.Text{String: encoded, Valid: true}})
	if err != nil {
		return storageError(ctx)
	}
	if n != 1 {
		return ErrFirstAdminProof
	}
	if err = q.AuditFirstAdmin(ctx, authdb.AuditFirstAdminParams{ActorUserID: owner.UserID, TenantID: owner.TenantID, Action: "auth.first_admin_accepted", Target: pgtype.Text{String: uuid.UUID(owner.UserID.Bytes).String(), Valid: true}}); err != nil {
		return storageError(ctx)
	}
	// No principal/session or MFA proof is manufactured. Ordinary login follows.
	if err = tx.Commit(ctx); err != nil {
		return storageError(ctx)
	}
	return nil
}
