package source

import (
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

// HourCursor is a keyset cursor, not a coverage or confirmation receipt.
// The empty cursor begins the hour. Cursors never cross hours or civil days.
type HourCursor struct {
	Time string
	ID   int64
}
type HoursPage struct {
	Delta
	Next HourCursor
}

// ReadHoursPage reads one bounded hour page in the usual SELECT-only RO/RR
// session. Cross-cycle continuation requires a durable receipt-confirmed cursor
// and the original pass checksum; never persist the unconfirmed lookahead.
func ReadHoursPage(ctx context.Context, c Config, password []byte, day string, hour int, after HourCursor, limit int) (HoursPage, error) {
	return readHoursPage(ctx, c, password, day, hour, after, limit, openIncremental)
}
func readHoursPage(ctx context.Context, c Config, password []byte, day string, hour int, after HourCursor, limit int, open func(*mysql.Config) (*sql.DB, error)) (HoursPage, error) {
	w, e := dayWindow(c, day)
	if !validIncrementalConfig(c, password) || e != nil || hour < 0 || hour > 23 || limit < 1 || limit > spool.MaxRows {
		return HoursPage{}, ErrConfig
	}
	if after.Time == "" {
		if after.ID != 0 {
			return HoursPage{}, ErrConfig
		}
	} else {
		stamp, e := time.Parse("2006-01-02 15:04:05", after.Time)
		if e != nil || stamp.Format("2006-01-02 15:04:05") != after.Time || after.Time[:10] != day || stamp.Hour() != hour || after.ID <= 0 {
			return HoursPage{}, ErrConfig
		}
	}
	q := "SELECT " + strings.Join(projection(), ",") + " FROM gerente.movment FORCE INDEX (filial_id) WHERE filial_id=? AND data_hora>=? AND data_hora<? AND HOUR(data_hora)=?"
	args := []any{c.SourceStore, w.FromLocal, w.UntilLocal, hour}
	if after.Time != "" {
		q += " AND (data_hora>? OR (data_hora=? AND movment_id>?))"
		args = append(args, after.Time, after.Time, after.ID)
	}
	q += " ORDER BY data_hora,movment_id LIMIT ?"
	args = append(args, limit+1)
	page := HoursPage{Next: after}
	_, e = readSource(ctx, c, password, open, func(ctx context.Context, tx *sql.Tx, md soldcore.SourceMetadata) error {
		rows, e := tx.QueryContext(ctx, q, args...)
		if e != nil {
			return ErrCapture
		}
		defer rows.Close()
		names, e := rows.Columns()
		if e != nil || !reflect.DeepEqual(names, projection()) {
			return ErrCapture
		}
		last := after
		count := 0
		for rows.Next() {
			count++
			r, id, e := scanIncrementalRow(rows, c)
			if e != nil || id <= 0 || count > limit+1 {
				return ErrCapture
			}
			stamp := *r.LocalTime
			h, _ := strconv.Atoi(stamp[11:13])
			if stamp < w.FromLocal || stamp >= w.UntilLocal || h != hour || stamp < last.Time || (stamp == last.Time && id <= last.ID) {
				return ErrCapture
			}
			last = HourCursor{stamp, id}
			if len(page.Rows) == limit {
				page.Truncated = true
			} else {
				page.Rows = append(page.Rows, r)
				page.MaxID = max(page.MaxID, id)
				page.Next = last
			}
		}
		if rows.Err() != nil || rows.Close() != nil {
			return ErrCapture
		}
		return verifyIncrementalSource(ctx, tx, md)
	})
	if e != nil {
		return HoursPage{}, ErrCapture
	}
	return page, nil
}
