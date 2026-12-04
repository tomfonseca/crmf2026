//go:build windows

package privatefs

import "golang.org/x/sys/windows"

// NT SERVICE\CRMFAgent is a deterministic Windows SERVICE SID, not a local
// user's SID and not the retired device identity. It must be granted AT BIRTH
// before SCM registration; LookupAccountName fails on a genuinely clean PC.
// Derived from SHA1(UTF16LE("CRMFAGENT")), the five LE uint32 SERVICE subauthorities.
// Native RtlCreateServiceSid agreement is tested independently of registration.
// Variable solely so the SCM integration test binary can pin CRMFAgentTest
// via -ldflags=-X. There is no runtime flag/environment override in the agent.
var agentServiceSID = "S-1-5-80-1248703148-1780780960-3361543044-3671829062-2267624773"

func fixedAgentSID() (*windows.SID, error) { return windows.StringToSid(agentServiceSID) }
