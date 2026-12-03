// Package privatefs provides private directory creation and exclusive leases.
package privatefs

import "errors"

var ErrPrivate = errors.New("private agent storage unavailable")
