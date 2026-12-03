package auth

import (
	"context"
	"github.com/google/uuid"
)

// DeviceInstructionRecipients resolves administrators from live memberships.
// Addresses are never taken from the enrollment request or a device profile.
func (e *Engine) DeviceInstructionRecipients(ctx context.Context, tenant, store uuid.UUID, copyNetwork bool) ([]string, []string, error) {
	p, ok := Principal(ctx)
	allowed := false
	if ok && p.Realm() == Platform {
		for _, g := range p.Grants() {
			if g.Role == "platform_admin" {
				allowed = true
			}
		}
	}
	if !allowed || tenant == uuid.Nil || store == uuid.Nil {
		return nil, nil, ErrForbidden
	}
	rows, err := e.sessions.pool.Query(ctx, `SELECT DISTINCT u.email::text,g.role FROM auth.users u JOIN auth.user_grants g ON g.user_id=u.id
 WHERE u.status='active' AND g.tenant_id=$1 AND ((g.role='store_manager' AND g.store_id=$2) OR ($3 AND g.role='network_admin' AND g.store_id IS NULL)) ORDER BY u.email::text,g.role LIMIT 33`, tenant, store, copyNetwork)
	if err != nil {
		return nil, nil, ErrUnavailable
	}
	defer rows.Close()
	to, cc := []string{}, []string{}
	seen := map[string]bool{}
	for rows.Next() {
		var email, role string
		if rows.Scan(&email, &role) != nil {
			return nil, nil, ErrUnavailable
		}
		if role == "store_manager" {
			to = append(to, email)
			seen[email] = true
		} else {
			cc = append(cc, email)
		}
	}
	if rows.Err() != nil || len(to) == 0 || len(to)+len(cc) > 32 {
		return nil, nil, ErrUnavailable
	}
	filtered := cc[:0]
	for _, email := range cc {
		if !seen[email] {
			filtered = append(filtered, email)
		}
	}
	return to, filtered, nil
}
