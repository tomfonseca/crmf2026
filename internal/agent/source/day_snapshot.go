package source

import (
	"context"
	"database/sql"
	"reflect"
	"strings"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/go-sql-driver/mysql"
)

// ReadDaySnapshot streams one full civil day in a single read-only RR snapshot.
// The consumer durably stages bounded pages; none may be sent before success.
func ReadDaySnapshot(ctx context.Context, c Config, password []byte, day string, consume func([]spool.Row) error) error {
	return readDaySnapshot(ctx, c, password, day, consume, openIncremental)
}
func readDaySnapshot(ctx context.Context, c Config, password []byte, day string, consume func([]spool.Row) error, open func(*mysql.Config) (*sql.DB, error)) error {
	w, e := dayWindow(c, day)
	if e != nil || !validIncrementalConfig(c, password) || consume == nil {
		return ErrConfig
	}
	_, e = readSource(ctx, c, password, open, func(ctx context.Context, tx *sql.Tx, md soldcore.SourceMetadata) error {
		q := "SELECT " + strings.Join(projection(), ",") + " FROM gerente.movment FORCE INDEX (filial_id) WHERE filial_id=? AND data_hora>=? AND data_hora<? ORDER BY data_hora,movment_id"
		rows, e := tx.QueryContext(ctx, q, c.SourceStore, w.FromLocal, w.UntilLocal)
		if e != nil {
			return ErrCapture
		}
		defer rows.Close()
		names, e := rows.Columns()
		if e != nil || !reflect.DeepEqual(names, projection()) {
			return ErrCapture
		}
		page := make([]spool.Row, 0, 1000)
		last := HourCursor{}
		for rows.Next() {
			r, id, e := scanIncrementalRow(rows, c)
			if e != nil || id <= 0 {
				return ErrCapture
			}
			stamp := *r.LocalTime
			if stamp < w.FromLocal || stamp >= w.UntilLocal || stamp < last.Time || stamp == last.Time && id <= last.ID {
				return ErrCapture
			}
			last = HourCursor{stamp, id}
			page = append(page, r)
			if len(page) == 1000 {
				if e = consume(page); e != nil {
					return e
				}
				page = make([]spool.Row, 0, 1000)
			}
		}
		if rows.Err() != nil || rows.Close() != nil {
			return ErrCapture
		}
		if len(page) > 0 {
			if e = consume(page); e != nil {
				return e
			}
		}
		return verifyIncrementalSource(ctx, tx, md)
	})
	if e != nil {
		return ErrCapture
	}
	return nil
}
