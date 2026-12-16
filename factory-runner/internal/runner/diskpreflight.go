package runner

import (
	"context"
	"fmt"
	"sync"
)

// minFreeBytes is the free space below which claims hold: an image pull, a
// clone or a build fails on a full disk, so every claimed job would be lost.
const (
	minFreeBytes  = 15 << 30
	gigabyteShift = 30
)

// Disk is a volume the runner watches: the data volume or Docker's.
type Disk struct {
	// Name labels it in status ("data", "docker"); Path is shown in the reason.
	Name, Path string
	// Free reads its free bytes.
	Free func(context.Context) (uint64, error)
}

// DiskReading is one disk's last known free space; Known is false when the
// read failed.
type DiskReading struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Free  uint64 `json:"free"`
	Known bool   `json:"known"`
}

// Text is the reading in words: "data 12 GB".
func (d DiskReading) Text() string {
	if !d.Known {
		return d.Name + " unknown"
	}
	return fmt.Sprintf("%s %d GB", d.Name, d.Free>>gigabyteShift)
}

// DiskMonitor probes the watched disks and remembers the readings for status.
type DiskMonitor struct {
	Disks []Disk
	// Min is the free bytes below which a disk holds claims; zero means 15 GB.
	Min uint64

	mu   sync.Mutex
	last []DiskReading
}

func (m *DiskMonitor) min() uint64 {
	if m.Min == 0 {
		return minFreeBytes
	}
	return m.Min
}

// Probe reads every disk and keeps the readings.
func (m *DiskMonitor) Probe(ctx context.Context) []DiskReading {
	out := make([]DiskReading, 0, len(m.Disks))
	for _, d := range m.Disks {
		free, err := d.Free(ctx)
		out = append(out, DiskReading{
			Name: d.Name, Path: d.Path, Free: free, Known: err == nil,
		})
	}
	m.mu.Lock()
	m.last = out
	m.mu.Unlock()
	return out
}

// Readings are the last probe's results.
func (m *DiskMonitor) Readings() []DiskReading {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]DiskReading(nil), m.last...)
}

// Low names the first disk below the threshold, "" when none is. An unknown
// size holds nothing: a job will tell.
func (m *DiskMonitor) Low(readings []DiskReading) string {
	for _, r := range readings {
		if r.Known && r.Free < m.min() {
			return fmt.Sprintf("disk nearly full: %s %d GB free, below %d GB; "+
				"claims resume above it", r.Path, r.Free>>gigabyteShift,
				m.min()>>gigabyteShift)
		}
	}
	return ""
}

// Preflight fails while a watched disk is below the threshold.
func (m *DiskMonitor) Preflight(ctx context.Context) error {
	if msg := m.Low(m.Probe(ctx)); msg != "" {
		return fmt.Errorf("%s", msg) //nolint:err113 // a reason for status
	}
	return nil
}
