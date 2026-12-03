//go:build windows

package journey

import (
	"golang.org/x/sys/windows"
	"testing"
)

func TestMachineCustodyRejectsPreUACPersonalOwnerAndGrant(t *testing.T) {
	user := "S-1-5-21-111-222-333-1001"
	service := "S-1-5-80-1248703148-1780780960-3361543044-3671829062-2267624773"
	for _, tc := range []struct {
		sddl        string
		agent, want bool
	}{{"O:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)", false, true}, {"O:SYD:P(A;;FA;;;SY)(A;;FA;;;BA)", false, true}, {"O:" + user + "D:P(A;;FA;;;SY)(A;;FA;;;BA)", false, false}, {"O:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FA;;;" + user + ")", false, false}, {"O:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FR;;;AU)", false, false}, {"O:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FA;;;" + service + ")", false, false}, {"O:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FA;;;" + service + ")", true, true}} {
		sd, e := windows.SecurityDescriptorFromString(tc.sddl)
		if e != nil {
			t.Fatal(e)
		}
		if got := machineDescriptor(sd, tc.agent); got != tc.want {
			t.Fatal("machine fixture admission mismatch")
		}
	}
}
