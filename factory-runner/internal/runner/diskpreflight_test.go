package runner_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func TestDiskPreflight(t *testing.T) {
	const limit = 5 << 30
	cases := []struct {
		name    string
		free    uint64
		err     error
		wantErr bool
	}{
		{"plenty", 50 << 30, nil, false},
		{"at the limit", limit, nil, false},
		{"short", 1 << 30, nil, true},
		{"unknown", 0, errors.New("statfs"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			check := runner.DiskPreflight("/data", func(string) (uint64, error) {
				return c.free, c.err
			})
			err := check(context.Background())
			assert.Equal(t, c.wantErr, err != nil)
		})
	}
}
