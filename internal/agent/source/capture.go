package source

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/storetime"
	"github.com/go-sql-driver/mysql"
)

var ErrCapture = errors.New("local capture incomplete; preserve spool and source; no cursor resume")

// CaptureLocal is a bounded LOCAL-ONLY development adapter, not a production
// collection command. It reads one store/day, at most 1000 retained rows plus
// one EOF lookahead. It preserves all states/NULLs, with no sales filtering or
// financial transformation. A caller still needs source/window authorization.
// No cursor input, upload, tenant/device identity or coverage authority exists.
func CaptureLocal(ctx context.Context, c Config, password []byte, day string, store *spool.Store) (spool.Receipt, error) {
	return captureLocal(ctx, c, password, day, store, func(mc *mysql.Config) (*sql.DB, error) {
		connector, e := mysql.NewConnector(mc)
		if e != nil {
			return nil, e
		}
		return sql.OpenDB(connector), nil
	})
}
func captureLocal(ctx context.Context, c Config, password []byte, day string, store *spool.Store, open func(*mysql.Config) (*sql.DB, error)) (spool.Receipt, error) {
	var zero spool.Receipt
	if c.Validate() != nil || len(password) == 0 || len(password) > 1024 || bytes.IndexByte(password, 0) >= 0 || store == nil || store.SourceStore() != c.SourceStore {
		return zero, ErrConfig
	}
	parser, e := storetime.New(c.Timezone)
	if e != nil {
		return zero, ErrConfig
	}
	window, e := parser.ResolveWindow(day, day)
	if e != nil {
		return zero, ErrConfig
	}
	lot, e := store.Begin(ctx, day)
	if e != nil {
		return zero, ErrCapture
	}
	defer lot.Stop()
	_, e = readSource(ctx, c, password, open, func(ctx context.Context, tx *sql.Tx, md soldcore.SourceMetadata) error {
		base := "SELECT " + strings.Join(projection(), ",") + " FROM gerente.movment FORCE INDEX (filial_id) WHERE filial_id=? AND data_hora>=? AND data_hora<?"
		var lastTime string
		var lastID int64
		seen := false
		total := 0
		for {
			q := base
			args := []any{c.SourceStore, window.FromLocal, window.UntilLocal}
			if seen {
				q += " AND (data_hora>? OR (data_hora=? AND movment_id>?))"
				args = append(args, lastTime, lastTime, lastID)
			}
			limit := 200
			if total == spool.MaxRows {
				limit = 1
			}
			q += " ORDER BY data_hora,movment_id LIMIT " + strconv.Itoa(limit)
			rows, e := tx.QueryContext(ctx, q, args...)
			if e != nil {
				return ErrCapture
			}
			names, e := rows.Columns()
			if e != nil || !reflect.DeepEqual(names, projection()) {
				_ = rows.Close()
				return ErrCapture
			}
			page := make([]spool.Row, 0, limit)
			for rows.Next() {
				if len(page) >= limit {
					_ = rows.Close()
					return ErrCapture
				}
				var raw [12]sql.RawBytes
				dest := make([]any, 12)
				for i := range raw {
					dest[i] = &raw[i]
				}
				if rows.Scan(dest...) != nil {
					_ = rows.Close()
					return ErrCapture
				}
				var cells [12]*string
				for i, v := range raw {
					if v != nil {
						s := string(v)
						cells[i] = &s
					}
				}
				page = append(page, spool.FromCells(cells))
			}
			err := rows.Err()
			closeErr := rows.Close()
			if err != nil || closeErr != nil {
				return ErrCapture
			}
			if total+len(page) > spool.MaxRows {
				return ErrCapture
			}
			// Conserve even unsupported flags/amounts BEFORE validating pagination keys.
			if lot.Append(ctx, page) != nil {
				return ErrCapture
			}
			for _, r := range page {
				if r.Filial == nil || *r.Filial != strconv.FormatInt(int64(c.SourceStore), 10) || r.Movement == nil || r.LocalTime == nil {
					return ErrCapture
				}
				id, e := strconv.ParseInt(*r.Movement, 10, 64)
				stamp := *r.LocalTime
				wall, te := time.Parse("2006-01-02 15:04:05", stamp)
				if e != nil || strconv.FormatInt(id, 10) != *r.Movement || te != nil || len(stamp) != 19 || wall.Format("2006-01-02 15:04:05") != stamp || stamp < window.FromLocal || stamp >= window.UntilLocal || (seen && (stamp < lastTime || (stamp == lastTime && id <= lastID))) {
					return ErrCapture
				}
				lastTime = stamp
				lastID = id
				seen = true
			}
			total += len(page)
			if len(page) < limit {
				break
			}
		}
		// First business SELECT acquired table MDL in this same transaction. Refuse
		// catalog changes between preflight and that first read, never mix views.
		after, e := metadata(ctx, tx)
		if e != nil || !reflect.DeepEqual(md, after) || checkIndex(ctx, tx) != nil {
			return ErrCapture
		}
		var engine string
		if tx.QueryRowContext(ctx, "SELECT ENGINE FROM information_schema.TABLES WHERE TABLE_SCHEMA='gerente' AND TABLE_NAME='movment' AND TABLE_TYPE='BASE TABLE' LIMIT 1").Scan(&engine) != nil || engine != "InnoDB" {
			return ErrCapture
		}
		return nil
	})
	if e != nil {
		return zero, ErrCapture
	}
	// Only after the same source transaction ended with confirmed ROLLBACK.
	receipt, e := lot.Seal(ctx)
	if e != nil {
		return zero, ErrCapture
	}
	return receipt, nil
}
