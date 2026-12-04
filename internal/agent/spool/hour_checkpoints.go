package spool

import "time"

func (p SyncPatch) validHours() bool {
	if len(p.Hours) == 0 {
		return true
	}
	d, err := time.Parse(time.DateOnly, p.Day)
	if err != nil || d.Format(time.DateOnly) != p.Day || len(p.Hours) > 24 || p.Pass != nil || p.Hour != nil || p.Finish {
		return false
	}
	var seen [24]bool
	for _, h := range p.Hours {
		if h.Hour < 0 || h.Hour > 23 || seen[h.Hour] || h.Sum.Count <= 0 {
			return false
		}
		seen[h.Hour] = true
	}
	return true
}
