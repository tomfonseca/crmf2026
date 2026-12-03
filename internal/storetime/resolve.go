// Package storetime resolves the approved pilot store-local DATETIME(0) profile.
// It performs no I/O, clock-derived decisions, normalization or admission.
package storetime

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
)

var (
	ErrDate        = errors.New("store local datetime invalid")
	ErrZone        = errors.New("store timezone rules unavailable")
	ErrNonexistent = errors.New("store local datetime does not exist")
	ErrAmbiguous   = errors.New("store local datetime is ambiguous")
)

const layout = "2006-01-02 15:04:05"

type Resolved struct {
	Raw          string
	BusinessDate string
	Timezone     string
	UTC          time.Time
	RulesSHA256  string
}

type Parser struct{ loc *time.Location }

// New accepts only the explicitly approved pilot zone; no host/environment
// lookup or fallback. Updating the pinned rules requires an explicit review.
func New(zone string) (*Parser, error) {
	if zone != "America/Sao_Paulo" {
		return nil, ErrZone
	}
	data, e := hex.DecodeString(saoPauloTZifHex)
	if e != nil {
		return nil, ErrZone
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != RulesSHA256 {
		return nil, ErrZone
	}
	loc, e := time.LoadLocationFromTZData(zone, data)
	if e != nil {
		return nil, ErrZone
	}
	return &Parser{loc: loc}, nil
}

// Resolve preserves the original second-precision civil datetime and local date.
// Years 2000..2100 follow the current canonical batch date profile. Errors yield
// zero, never a guessed instant or a normalized invalid/ambiguous local time.
func (p *Parser) Resolve(raw string) (Resolved, error) {
	if p == nil || p.loc == nil {
		return Resolved{}, ErrZone
	}
	if len(raw) != 19 {
		return Resolved{}, ErrDate
	}
	wall, e := time.Parse(layout, raw)
	if e != nil || wall.Year() < 2000 || wall.Year() > 2100 || wall.Format(layout) != raw {
		return Resolved{}, ErrDate
	}
	return p.resolveWall(raw, wall)
}

// resolveWall is internal: callers already validated their civil domain. The
// window builder alone may resolve2101-01-01midnight as an EXCLUSIVE upper bound.
// It never broadens Resolve's supported point-in-time profile.
func (p *Parser) resolveWall(raw string, wall time.Time) (Resolved, error) {
	// Every candidate UTC instant is wall-minus-offset. Enumerate ALL distinct
	// offsets in the bounded UTC neighborhood, not guessed samples around a
	// time.Date result (which silently chooses one side of a fold/gap).
	const bound = 24 * time.Hour
	hi := wall.Add(bound)
	cursor := wall.Add(-bound)
	var match time.Time
	found := false
	complete := false
	for range 64 {
		zoned := cursor.In(p.loc)
		_, offset := zoned.Zone()
		if offset < -24*60*60 || offset > 24*60*60 {
			return Resolved{}, ErrZone
		}
		candidate := wall.Add(-time.Duration(offset) * time.Second)
		if candidate.In(p.loc).Format(layout) == raw {
			if found && !candidate.Equal(match) {
				return Resolved{}, ErrAmbiguous
			}
			found = true
			match = candidate
		}
		_, end := zoned.ZoneBounds()
		if end.IsZero() || end.After(hi) {
			complete = true
			break
		}
		if !end.After(cursor) {
			return Resolved{}, ErrZone
		}
		cursor = end
	}
	if !complete {
		return Resolved{}, ErrZone
	}
	if !found {
		return Resolved{}, ErrNonexistent
	}
	return Resolved{Raw: raw, BusinessDate: raw[:10], Timezone: p.loc.String(), UTC: match.UTC(), RulesSHA256: RulesSHA256}, nil
}
