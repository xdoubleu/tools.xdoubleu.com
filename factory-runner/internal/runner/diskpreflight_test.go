package runner

import (
	"context"
	"errors"
	"testing"
)

func TestDiskPreflight(t *testing.T) {
	cases := []struct {
		name    string
		free    uint64
		err     error
		wantErr bool
	}{
		{"plenty", 50 << 30, nil, false},
		{"at the limit", minFreeBytes, nil, false},
		{"short", 1 << 30, nil, true},
		{"unknown", 0, errors.New("statfs"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := DiskPreflight(func() (uint64, error) { return c.free, c.err })(context.Background())
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, want error %v", err, c.wantErr)
			}
		})
	}
}
