package app

import "time"

// historyFrom is the shared history boundary for agent policy, the Dash and
// QG progress. Callers pass an instant; the policy calendar is São Paulo.
func historyFrom(now time.Time, months int) (string, error) {
	// app embeds time/tzdata, so Windows hosts do not need a zoneinfo install.
	zone, e := time.LoadLocation("America/Sao_Paulo")
	if e != nil {
		return "", e
	}
	local := now.In(zone)
	// Normalize to day one BEFORE subtracting months: Go's AddDate on the
	// 29th/30th/31st can otherwise overflow into the wrong resulting month.
	return time.Date(local.Year(), local.Month()-time.Month(months), 1, 0, 0, 0, 0, zone).Format(time.DateOnly), nil
}
