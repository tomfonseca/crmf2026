package source

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/storetime"
	"github.com/go-sql-driver/mysql"
)

var ErrClock = errors.New("agent source clock unconfirmed; preserve original state; no host-clock fallback or automatic window")

const clockLayout = "2006-01-02 15:04:05.000000"
const clockQuery = "SELECT DATE_FORMAT(NOW(6),'%Y-%m-%d %H:%i:%s.%f') AS source_now,DATE_FORMAT(UTC_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f') AS source_utc LIMIT 1"

// ClockObservation is a point sample, NOT proof of clock accuracy, completeness,
// generation/window authority or continuation of the source snapshot. LocalDate
// describes NOW only; it never claims that restored business rows are current.
type ClockObservation struct {
	Schema            int       `json:"schema_version"`
	Scope             string    `json:"scope"`
	LocalTime         string    `json:"source_local_time"`
	LocalDate         string    `json:"source_local_date"`
	UTC               time.Time `json:"source_utc"`
	Timezone          string    `json:"timezone"`
	RulesSHA256       string    `json:"rules_sha256"`
	ReadOnly          bool      `json:"read_only"`
	BusinessRowsRead  int       `json:"business_rows_read"`
	CaptureAuthorized bool      `json:"capture_authorized"`
}

// ProbeClock reads ONLY the session clock after the same original bounded
// RO/RR/account/metadata preflight as Diagnose. It does not SET time_zone, mutate
// source/global state, access business rows, retry, persist or authorize capture.
// Nonmatching session zone is an error, not an excuse to silently convert NOW.
func ProbeClock(ctx context.Context, c Config, password []byte) (ClockObservation, error) {
	return probeClock(ctx, c, password, func(mc *mysql.Config) (*sql.DB, error) {
		connector, e := mysql.NewConnector(mc)
		if e != nil {
			return nil, e
		}
		return sql.OpenDB(connector), nil
	})
}
func probeClock(ctx context.Context, c Config, password []byte, open func(*mysql.Config) (*sql.DB, error)) (ClockObservation, error) {
	var result ClockObservation
	_, e := readSource(ctx, c, password, open, func(ctx context.Context, tx *sql.Tx, _ soldcore.SourceMetadata) error {
		rows, e := tx.QueryContext(ctx, clockQuery)
		if e != nil {
			return ErrClock
		}
		names, e := rows.Columns()
		if e != nil || len(names) != 2 || names[0] != "source_now" || names[1] != "source_utc" {
			_ = rows.Close()
			return ErrClock
		}
		var local, utc string
		if !rows.Next() || rows.Scan(&local, &utc) != nil {
			_ = rows.Close()
			return ErrClock
		}
		extra := rows.Next()
		re := rows.Err()
		ce := rows.Close()
		if extra || re != nil || ce != nil {
			return ErrClock
		}
		result, e = resolveClock(c.Timezone, local, utc)
		return e
	})
	if e != nil {
		return ClockObservation{}, e
	}
	return result, nil
}
func resolveClock(zone, local, utc string) (ClockObservation, error) {
	var zero ClockObservation
	if len(local) != 26 || len(utc) != 26 {
		return zero, ErrClock
	}
	wall, e := time.Parse(clockLayout, local)
	if e != nil || wall.Format(clockLayout) != local {
		return zero, ErrClock
	}
	stamp, e := time.Parse(clockLayout, utc)
	if e != nil || stamp.Year() < 2000 || stamp.Year() > 2100 || stamp.Format(clockLayout) != utc {
		return zero, ErrClock
	}
	parser, e := storetime.New(zone)
	if e != nil {
		return zero, ErrClock
	}
	resolved, e := parser.Resolve(local[:19])
	if e != nil || !resolved.UTC.Add(time.Duration(wall.Nanosecond())).Equal(stamp) {
		return zero, ErrClock
	}
	return ClockObservation{Schema: 1, Scope: "mariadb_session_clock_only", LocalTime: local, LocalDate: resolved.BusinessDate, UTC: stamp.UTC(), Timezone: resolved.Timezone, RulesSHA256: resolved.RulesSHA256, ReadOnly: true}, nil
}
