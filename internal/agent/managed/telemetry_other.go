//go:build !windows

package managed

import "github.com/crmf/crmf/internal/shared/agentcontrol"

// No Windows/disk values fabricated from another host/platform.
func platformTelemetry(string) agentcontrol.Telemetry { return agentcontrol.Telemetry{} }
