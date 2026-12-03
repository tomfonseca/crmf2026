package source

import (
	"bytes"
	"context"
	"database/sql"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/go-sql-driver/mysql"
)

// Delta is a bounded raw snapshot ordered by movement ID. MaxID describes only
// retained rows, not the lookahead or source completeness (which needs checksum).
type Delta struct {
	MaxID     int64
	Rows      []spool.Row
	Truncated bool
}

const probeSQL = "SELECT MAX(movment_id) FROM gerente.movment FORCE INDEX (PRIMARY) WHERE filial_id=?"

func deltaSQL() string {
	return "SELECT " + strings.Join(projection(), ",") + " FROM gerente.movment FORCE INDEX (PRIMARY) WHERE filial_id=? AND movment_id>? ORDER BY movment_id LIMIT ?"
}

// Probe returns the store's highest movement ID, or zero for an empty store.
// A maximum alone is not proof of completeness, including across ID resets.
func Probe(ctx context.Context, c Config, password []byte) (int64, error) {
	return probe(ctx, c, password, openIncremental)
}

func probe(ctx context.Context, c Config, password []byte, open func(*mysql.Config) (*sql.DB, error)) (int64, error) {
	if !validIncrementalConfig(c, password) {
		return 0, ErrConfig
	}
	var maxID sql.NullInt64
	_, e := readSource(ctx, c, password, open, func(ctx context.Context, tx *sql.Tx, md soldcore.SourceMetadata) error {
		if tx.QueryRowContext(ctx, probeSQL, c.SourceStore).Scan(&maxID) != nil {
			return ErrCapture
		}
		return verifyIncrementalSource(ctx, tx, md)
	})
	if e != nil {
		return 0, ErrCapture
	}
	return maxID.Int64, nil
}

// ReadDelta reads movement IDs above max(after-overlap, 0). Overlap is in IDs,
// not rows: gaps and shared sequences can yield fewer rows than overlap.
// No spool, watermark, central communication or source mutation is performed.
func ReadDelta(ctx context.Context, c Config, password []byte, after, overlap int64, limit int) (Delta, error) {
	return readDelta(ctx, c, password, after, overlap, limit, openIncremental)
}

func readDelta(ctx context.Context, c Config, password []byte, after, overlap int64, limit int, open func(*mysql.Config) (*sql.DB, error)) (Delta, error) {
	if !validIncrementalConfig(c, password) || after < 0 || overlap < 0 || limit < 1 || limit > spool.MaxRows {
		return Delta{}, ErrConfig
	}
	// Compare before subtracting so even extreme int64 inputs cannot underflow.
	cursor := int64(0)
	if after > overlap {
		cursor = after - overlap
	}
	var delta Delta
	_, e := readSource(ctx, c, password, open, func(ctx context.Context, tx *sql.Tx, md soldcore.SourceMetadata) error {
		for {
			pageLimit := min(200, limit-len(delta.Rows))
			if pageLimit == 0 {
				pageLimit = 1 // One validated lookahead, never returned as a row.
			}
			rows, e := tx.QueryContext(ctx, deltaSQL(), c.SourceStore, cursor, pageLimit)
			if e != nil {
				return ErrCapture
			}
			names, e := rows.Columns()
			if e != nil || !reflect.DeepEqual(names, projection()) {
				_ = rows.Close()
				return ErrCapture
			}
			count := 0
			for rows.Next() {
				count++
				if count > pageLimit {
					_ = rows.Close()
					return ErrCapture
				}
				var raw [12]sql.RawBytes
				dest := make([]any, len(raw))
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
						s := string(v) // Copy RawBytes before the next Next/Close.
						cells[i] = &s
					}
				}
				r := spool.FromCells(cells)
				if r.Filial == nil || *r.Filial != strconv.FormatInt(int64(c.SourceStore), 10) || r.Movement == nil || r.LocalTime == nil {
					_ = rows.Close()
					return ErrCapture
				}
				id, ie := strconv.ParseInt(*r.Movement, 10, 64)
				stamp := *r.LocalTime
				wall, te := time.Parse("2006-01-02 15:04:05", stamp)
				if ie != nil || strconv.FormatInt(id, 10) != *r.Movement || id <= cursor || te != nil || len(stamp) != 19 || wall.Format("2006-01-02 15:04:05") != stamp {
					_ = rows.Close()
					return ErrCapture
				}
				cursor = id
				if len(delta.Rows) == limit {
					delta.Truncated = true
				} else {
					delta.Rows = append(delta.Rows, r)
					delta.MaxID = id
				}
			}
			err := rows.Err()
			closeErr := rows.Close()
			if err != nil || closeErr != nil {
				return ErrCapture
			}
			if count < pageLimit || delta.Truncated {
				break
			}
		}
		return verifyIncrementalSource(ctx, tx, md)
	})
	if e != nil {
		return Delta{}, ErrCapture
	}
	// readSource confirms rollback before any result escapes.
	return delta, nil
}

func validIncrementalConfig(c Config, password []byte) bool {
	return c.Validate() == nil && len(password) > 0 && len(password) <= 1024 && bytes.IndexByte(password, 0) < 0
}

func openIncremental(mc *mysql.Config) (*sql.DB, error) {
	connector, e := mysql.NewConnector(mc)
	if e != nil {
		return nil, e
	}
	return sql.OpenDB(connector), nil
}

func verifyIncrementalSource(ctx context.Context, tx *sql.Tx, md soldcore.SourceMetadata) error {
	// The business SELECT acquired table MDL. Recheck the catalog in the same
	// transaction, as CaptureLocal does, so preflight cannot race schema drift.
	after, e := metadata(ctx, tx)
	if e != nil || !reflect.DeepEqual(md, after) || checkIndex(ctx, tx) != nil {
		return ErrCapture
	}
	var engine string
	if tx.QueryRowContext(ctx, "SELECT ENGINE FROM information_schema.TABLES WHERE TABLE_SCHEMA='gerente' AND TABLE_NAME='movment' AND TABLE_TYPE='BASE TABLE' LIMIT 1").Scan(&engine) != nil || engine != "InnoDB" {
		return ErrCapture
	}
	return nil
}
