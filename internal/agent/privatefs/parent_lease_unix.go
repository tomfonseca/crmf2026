//go:build !windows

package privatefs

// ParentLease is a no-op off Windows; existing Unix ownership/mode checks apply.
type ParentLease struct{}

func AcquireParents(string) (*ParentLease, error) { return &ParentLease{}, nil }
func (*ParentLease) Close() error                 { return nil }
