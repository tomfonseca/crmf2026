//go:build !windows

package inventory

import "github.com/crmf/crmf/internal/shared/machineinfo"

// The supported installer is Windows-only. No invented Linux host inventory.
func Collect() machineinfo.Report { return machineinfo.Report{Schema: 1} }
