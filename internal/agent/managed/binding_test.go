package managed

import (
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
	"testing"
)

func TestExpectedDeviceDoesNotReplaceOriginalBinding(t *testing.T) {
	tenant, store, device := uuid.New(), uuid.New(), uuid.New()
	original := rawprotocol.Identity{TenantID: tenant, StoreID: store, DeviceID: device}
	s := &Store{config: Config{Profile: Profile{ExpectedTenantID: tenant, ExpectedStoreID: store}}}
	if !s.matchesIdentity(original) {
		t.Fatal("legacy binding changed")
	}
	s.config.ExpectedDeviceID = &device
	if !s.matchesIdentity(original) {
		t.Fatal("reserved device rejected")
	}
	other := original
	other.DeviceID = uuid.New()
	if s.matchesIdentity(other) {
		t.Fatal("same-store replacement silently accepted")
	}
	other = original
	other.StoreID = uuid.New()
	if s.matchesIdentity(other) {
		t.Fatal("foreign store accepted")
	}
}
