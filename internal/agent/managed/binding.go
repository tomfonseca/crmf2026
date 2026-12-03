package managed

import "github.com/crmf/crmf/internal/shared/rawprotocol"

// Expected tenant/store are LOCAL operator assertions, never pairing selectors.
// A wrong QG code cannot silently bind ERP rows to another store/network.
func (s *Store) matchesIdentity(i rawprotocol.Identity) bool {
	return i.Valid() && i.TenantID == s.config.ExpectedTenantID && i.StoreID == s.config.ExpectedStoreID && (s.config.ExpectedDeviceID == nil || *s.config.ExpectedDeviceID == i.DeviceID)
}
