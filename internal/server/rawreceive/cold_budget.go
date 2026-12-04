package rawreceive

import (
	"context"
	"errors"
	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/jackc/pgx/v5"
)

// A cold retry storm cannot exhaust the hot reception attempt budget.
func (s *ColdService) charge(ctx context.Context, token string) error {
	_, e := s.base.auth.WithSession(ctx, token, func(tx pgx.Tx, p deviceauth.Principal) error {
		var n int
		e := tx.QueryRow(ctx, `INSERT INTO core.cold_reception_attempts(device_id,window_start,attempts) VALUES($1,statement_timestamp(),1)
 ON CONFLICT(device_id) DO UPDATE SET
 window_start=CASE WHEN cold_reception_attempts.window_start<=statement_timestamp()-interval '1 minute' THEN statement_timestamp() ELSE cold_reception_attempts.window_start END,
 attempts=CASE WHEN cold_reception_attempts.window_start<=statement_timestamp()-interval '1 minute' THEN 1 ELSE cold_reception_attempts.attempts+1 END
 WHERE cold_reception_attempts.window_start<=statement_timestamp()-interval '1 minute' OR cold_reception_attempts.attempts<120 RETURNING attempts`, p.DeviceID()).Scan(&n)
		if errors.Is(e, pgx.ErrNoRows) {
			return ErrLimit
		}
		return e
	})
	return e
}
