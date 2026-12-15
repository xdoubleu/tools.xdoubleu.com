//nolint:exhaustruct // tests set only the fields they exercise
package runner_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func disk(name string, free uint64, err error) runner.Disk {
	return runner.Disk{Name: name, Path: "/" + name,
		Free: func(context.Context) (uint64, error) { return free, err }}
}

func TestDiskPreflight(t *testing.T) {
	const limit = 15 << 30
	cases := []struct {
		name  string
		disks []runner.Disk
		want  string
	}{
		{"plenty", []runner.Disk{disk("volume", 50<<30, nil)}, ""},
		{"at the limit", []runner.Disk{disk("volume", limit, nil)}, ""},
		{"short", []runner.Disk{disk("volume", 1<<30, nil)},
			"disk nearly full: /volume 1 GB"},
		{"second disk short", []runner.Disk{
			disk("volume", 50<<30, nil), disk("docker", 2<<30, nil),
		}, "disk nearly full: /docker 2 GB"},
		{"unknown", []runner.Disk{disk("volume", 0, errors.New("statfs"))}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := &runner.DiskMonitor{Disks: c.disks}
			err := m.Preflight(context.Background())
			if c.want == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, c.want)
		})
	}
}

func TestDiskMonitorReadings(t *testing.T) {
	m := &runner.DiskMonitor{Disks: []runner.Disk{
		disk("volume", 40<<30, nil), disk("docker", 0, errors.New("no colima")),
	}}
	assert.Empty(t, m.Readings())
	m.Probe(context.Background())
	got := m.Readings()
	assert.Equal(t, "volume 40 GB", got[0].Text())
	assert.Equal(t, "docker unknown", got[1].Text())
}
