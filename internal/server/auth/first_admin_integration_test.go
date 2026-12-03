//go:build integration

package auth

// Acceptance of this module is exercised through HTTPS in httpapi; unit guards
// below also ensure the production path cannot be constructed without policy.
import "testing"

func TestFirstAdminRequiresEngineAndPolicy(t *testing.T) {
	if _, err := NewFirstAdmins(nil, nil); err == nil {
		t.Fatal("missing authenticated engine/policy accepted")
	}
}
