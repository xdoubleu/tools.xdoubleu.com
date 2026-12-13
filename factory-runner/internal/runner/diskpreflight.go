package runner

import (
	"context"
	"fmt"
)

// minFreeBytes is the free space below which claims hold: a job VM's image
// pull and mounts fail on a full disk, so every claimed job would be lost.
const (
	minFreeBytes  = 5 << 30
	gigabyteShift = 30
)

// DiskPreflight fails while the volume has less than minFreeBytes free. free
// of dir's volume reports the free bytes; a failed read passes, to let a job
// tell.
func DiskPreflight(
	dir string, free func(string) (uint64, error),
) func(context.Context) error {
	return func(context.Context) error {
		n, err := free(dir)
		if err != nil || n >= minFreeBytes {
			return nil //nolint:nilerr // an unknown size holds nothing
		}
		return fmt.Errorf("the disk has %d GB free, below %d GB; "+
			"free space or prune VM images, claims resume above it",
			n>>gigabyteShift, minFreeBytes>>gigabyteShift)
	}
}
