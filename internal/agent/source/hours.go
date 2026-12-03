package source

import (
	"context"
	"database/sql"
	"reflect"
	"strconv"
	"strings"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/go-sql-driver/mysql"
)

func hoursSQL(n int) string {
	return "SELECT " + strings.Join(projection(), ",") + " FROM gerente.movment FORCE INDEX (filial_id) WHERE filial_id=? AND data_hora>=? AND data_hora<? AND HOUR(data_hora) IN (" + strings.TrimSuffix(strings.Repeat("?,", n), ",") + ") ORDER BY data_hora,movment_id LIMIT ?"
}

// ReadHours reads only requested local hours, ordered by local time then ID.
// MaxID is the highest retained ID, not necessarily the last row's ID.
func ReadHours(ctx context.Context, c Config, password []byte, day string, hours []int, limit int) (Delta, error) {
	return readHours(ctx, c, password, day, hours, limit, openIncremental)
}

func readHours(ctx context.Context, c Config, password []byte, day string, hours []int, limit int, open func(*mysql.Config) (*sql.DB, error)) (Delta, error) {
	w, e := dayWindow(c, day)
	if !validIncrementalConfig(c, password) || e != nil || limit < 1 || limit > spool.MaxRows {
		return Delta{}, ErrConfig
	}
	var wanted [24]bool
	for _, h := range hours {
		if h < 0 || h > 23 {
			return Delta{}, ErrConfig
		}
		wanted[h] = true
	}
	args := []any{c.SourceStore, w.FromLocal, w.UntilLocal}
	for h, want := range wanted {
		if want {
			args = append(args, h)
		}
	}
	n := len(args) - 3
	if n == 0 {
		return Delta{}, nil
	}
	args = append(args, limit+1)
	var delta Delta
	_, e = readSource(ctx, c, password, open, func(ctx context.Context, tx *sql.Tx, md soldcore.SourceMetadata) error {
		rows, e := tx.QueryContext(ctx, hoursSQL(n), args...)
		if e != nil {
			return ErrCapture
		}
		defer rows.Close()
		names, e := rows.Columns()
		if e != nil || !reflect.DeepEqual(names, projection()) {
			return ErrCapture
		}
		var lastTime string
		var lastID int64
		count := 0
		for rows.Next() {
			count++
			r, id, e := scanIncrementalRow(rows, c)
			if e != nil || id <= 0 || count > limit+1 {
				return ErrCapture
			}
			stamp := *r.LocalTime
			hour, _ := strconv.Atoi(stamp[11:13]) // scanIncrementalRow checked the format.
			if stamp < w.FromLocal || stamp >= w.UntilLocal || !wanted[hour] || (count > 1 && (stamp < lastTime || (stamp == lastTime && id <= lastID))) {
				return ErrCapture
			}
			lastTime, lastID = stamp, id
			if len(delta.Rows) == limit {
				delta.Truncated = true
			} else {
				delta.Rows = append(delta.Rows, r)
				delta.MaxID = max(delta.MaxID, id)
			}
		}
		if rows.Err() != nil || rows.Close() != nil {
			return ErrCapture
		}
		return verifyIncrementalSource(ctx, tx, md)
	})
	if e != nil {
		return Delta{}, ErrCapture
	}
	return delta, nil
}
