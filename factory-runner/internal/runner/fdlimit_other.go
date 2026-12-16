//go:build !unix

package runner

// FileLimit knows no limit off unix.
func FileLimit() (uint64, uint64, error) { return 0, 0, nil }

// RaiseFileLimit does nothing off unix.
func RaiseFileLimit(uint64) (uint64, uint64, error) { return 0, 0, nil }
