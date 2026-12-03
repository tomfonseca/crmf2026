package source

import (
	"context"
	"database/sql"
	"math"
	"strconv"
	"strings"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/crmf/crmf/internal/storetime"
	"github.com/go-sql-driver/mysql"
)

type HourSum struct {
	Hour int
	Sum  rawsales.Checksum
}

type DaySum struct {
	Day   string
	Total rawsales.Checksum
	Hours []HourSum // Only populated hours, ordered ascending.
}

type Cycle struct {
	MaxID int64
	Delta Delta
	Today DaySum
}

// rowCRCExpr uses a hex literal for backslash-N so SQL_MODE cannot change
// the NULL sentinel. CAST preserves the same DATETIME/DECIMAL text as raw rows.
func rowCRCExpr() string {
	cells := make([]string, 0, 12)
	for _, col := range projection() {
		cells = append(cells, "IFNULL(CAST("+col+" AS CHAR),0x5C4E)")
	}
	return "CRC32(CONCAT_WS(CHAR(31)," + strings.Join(cells, ",") + "))"
}

func daySumSQL() string {
	crc := rowCRCExpr()
	return "SELECT HOUR(data_hora),COUNT(*),SUM(" + crc + "),BIT_XOR(" + crc + ") FROM gerente.movment FORCE INDEX (filial_id) WHERE filial_id=? AND data_hora>=? AND data_hora<? GROUP BY HOUR(data_hora) ORDER BY HOUR(data_hora)"
}

func dayWindow(c Config, day string) (storetime.Window, error) {
	parser, e := storetime.New(c.Timezone)
	if e != nil {
		return storetime.Window{}, ErrConfig
	}
	w, e := parser.ResolveWindow(day, day)
	if e != nil {
		return storetime.Window{}, ErrConfig
	}
	return w, nil
}

// ReadCycle probes, reads the ID delta and checksums the local day in one
// read-only repeatable-read transaction, with a single preflight and recheck.
func ReadCycle(ctx context.Context, c Config, password []byte, day string, after, overlap int64, limit int) (Cycle, error) {
	return readCycle(ctx, c, password, day, after, overlap, limit, openIncremental)
}

func readCycle(ctx context.Context, c Config, password []byte, day string, after, overlap int64, limit int, open func(*mysql.Config) (*sql.DB, error)) (Cycle, error) {
	w, e := dayWindow(c, day)
	if !validIncrementalConfig(c, password) || e != nil || after < 0 || overlap < 0 || limit < 1 || limit > spool.MaxRows {
		return Cycle{}, ErrConfig
	}
	var cycle Cycle
	_, e = readSource(ctx, c, password, open, func(ctx context.Context, tx *sql.Tx, md soldcore.SourceMetadata) error {
		var e error
		if cycle.MaxID, e = probeTx(ctx, tx, c); e != nil {
			return e
		}
		if cycle.Delta, e = readDeltaTx(ctx, tx, c, after, overlap, limit); e != nil {
			return e
		}
		if cycle.Today, e = readDaySumTx(ctx, tx, c, w); e != nil {
			return e
		}
		return verifyIncrementalSource(ctx, tx, md)
	})
	if e != nil {
		return Cycle{}, ErrCapture
	}
	return cycle, nil
}

// ReadDaySums preserves the requested day order; all results share one snapshot.
func ReadDaySums(ctx context.Context, c Config, password []byte, days []string) ([]DaySum, error) {
	return readDaySums(ctx, c, password, days, openIncremental)
}

func readDaySums(ctx context.Context, c Config, password []byte, days []string, open func(*mysql.Config) (*sql.DB, error)) ([]DaySum, error) {
	if !validIncrementalConfig(c, password) {
		return nil, ErrConfig
	}
	windows := make([]storetime.Window, len(days))
	for i, day := range days {
		var e error
		if windows[i], e = dayWindow(c, day); e != nil {
			return nil, ErrConfig
		}
	}
	if len(days) == 0 {
		return nil, nil
	}
	var sums []DaySum
	_, e := readSource(ctx, c, password, open, func(ctx context.Context, tx *sql.Tx, md soldcore.SourceMetadata) error {
		for _, w := range windows {
			sum, e := readDaySumTx(ctx, tx, c, w)
			if e != nil {
				return e
			}
			sums = append(sums, sum)
		}
		return verifyIncrementalSource(ctx, tx, md)
	})
	if e != nil {
		return nil, ErrCapture
	}
	return sums, nil
}

func readDaySumTx(ctx context.Context, tx *sql.Tx, c Config, w storetime.Window) (DaySum, error) {
	sum := DaySum{Day: w.FromDate}
	rows, e := tx.QueryContext(ctx, daySumSQL(), c.SourceStore, w.FromLocal, w.UntilLocal)
	if e != nil {
		return DaySum{}, ErrCapture
	}
	defer rows.Close()
	last := -1
	for rows.Next() {
		var h HourSum
		var decimal string // SUM(CRC32) is DECIMAL, not an int64.
		if rows.Scan(&h.Hour, &h.Sum.Count, &decimal, &h.Sum.Xor) != nil {
			return DaySum{}, ErrCapture
		}
		h.Sum.Sum, e = strconv.ParseUint(decimal, 10, 64)
		if e != nil || h.Hour <= last || h.Hour > 23 || h.Sum.Count <= 0 || h.Sum.Count > math.MaxInt64-sum.Total.Count || h.Sum.Sum > math.MaxUint64-sum.Total.Sum {
			return DaySum{}, ErrCapture
		}
		last = h.Hour
		sum.Hours = append(sum.Hours, h)
		sum.Total.Count += h.Sum.Count
		sum.Total.Sum += h.Sum.Sum
		sum.Total.Xor ^= h.Sum.Xor
	}
	if rows.Err() != nil || rows.Close() != nil {
		return DaySum{}, ErrCapture
	}
	return sum, nil
}
