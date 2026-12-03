package spool

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

// ObserveUsage opens EXISTING SQLite in mode=ro under the original spool lease.
// No mkdir/creation, journal repair, schema upgrade, receipt/sequence mutation or
// artifact adoption. Bad/missing/locked state returns no partial observation.
// This is resource use, never financial completeness, upload/delete authority.
func ObserveUsage(ctx context.Context, root string, store int32) (result agentcontrol.SpoolUsage, err error) {
	s, e := open(ctx, root, store, false, true)
	if e != nil {
		return result, e
	}
	root = s.root
	before, e := os.Lstat(root)
	if e != nil {
		_ = s.Close()
		return result, ErrState
	}
	defer func() {
		if s.Close() != nil {
			result = agentcontrol.SpoolUsage{}
			err = ErrState
		}
	}()
	report, e := s.Inspect(ctx)
	if e != nil {
		return result, ErrState
	}
	for _, lot := range report.Lots {
		result.Lots++
		switch lot.State {
		case "reading":
			result.Reading++
		case "ready":
			result.Ready++
		case "abandoned":
			result.Abandoned++
		default:
			return agentcontrol.SpoolUsage{}, ErrState
		}
	}
	for _, t := range report.Transfers {
		switch t.State {
		case "prepared":
			result.Prepared++
		case "raw_received":
			result.RawReceived++
		case "reserve_attempted", "reserved", "upload_attempted":
			result.Uncertain++
		default:
			return agentcontrol.SpoolUsage{}, ErrState
		}
	}
	entries, e := os.ReadDir(root)
	if e != nil {
		return agentcontrol.SpoolUsage{}, ErrState
	}
	for _, entry := range entries {
		st, e := os.Lstat(filepath.Join(root, entry.Name()))
		if e != nil || !st.Mode().IsRegular() || checkPrivate(filepath.Join(root, entry.Name())) != nil {
			return agentcontrol.SpoolUsage{}, ErrState
		}
		result.TotalBytes += st.Size()
		if strings.HasSuffix(entry.Name(), ".parquet") {
			result.ArtifactBytes += st.Size()
		}
	}
	after, e := os.Lstat(root)
	if e != nil || !os.SameFile(before, after) || ctx.Err() != nil || !(agentcontrol.Telemetry{Spool: &result}).Valid() {
		return agentcontrol.SpoolUsage{}, ErrState
	}
	return result, nil
}
