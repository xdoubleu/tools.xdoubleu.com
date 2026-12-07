package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// ErrNixStore marks a preflight failure of the shared Nix store, the one a
// re-attach can cure.
var ErrNixStore = errors.New("the Nix store is unreadable")

const (
	// nixImageName is the sparsebundle beside the mount point's directory.
	nixImageName = "nix-store.sparsebundle"
	// remountBackoff doubles after each failed re-attach, up to remountBackoffMax.
	remountBackoff    = time.Minute
	remountBackoffMax = 30 * time.Minute
	// remountShiftMax caps the doubling so the shift cannot overflow.
	remountShiftMax = 10
)

// NixRemounter re-attaches the store's disk image at its mount point.
type NixRemounter struct {
	// Dir is the mount point; the image is nix-store.sparsebundle beside it.
	Dir  string
	Exec Execer
}

// Remount force-ejects whatever is mounted at Dir and attaches the image there
// again. Nothing may be using the store: the caller checks that no VM runs.
func (m NixRemounter) Remount(ctx context.Context) error {
	image := filepath.Join(filepath.Dir(filepath.Clean(m.Dir)), nixImageName)
	// A failed eject is not fatal: the volume may be gone already.
	ejectErr := m.run(ctx, "eject", "force", m.Dir)
	if err := m.run(ctx, "image", "attach", "--nobrowse",
		"--mountOptions", "noowners", "--mountPoint", m.Dir, image); err != nil {
		if ejectErr != nil {
			return fmt.Errorf("%w (eject: %w)", err, ejectErr)
		}
		return err
	}
	return nil
}

func (m NixRemounter) run(ctx context.Context, args ...string) error {
	var out bytes.Buffer
	code, err := m.Exec.Exec(ctx, append([]string{"diskutil"}, args...), nil, &out)
	if err != nil {
		return fmt.Errorf("diskutil %s: %w", args[0], err)
	}
	if code != 0 {
		return fmt.Errorf("diskutil %s exited %d: %s", args[0], code,
			strings.TrimSpace(out.String()))
	}
	return nil
}

// remountNix re-attaches the store after its preflight failed, and says whether
// to probe again. It never runs while a job is in flight, and backs off after a
// failure; the failure becomes the stall reason.
func (r *JobRunner) remountNix(ctx context.Context, cause error) bool {
	if r.Remount == nil || !errors.Is(cause, ErrNixStore) || len(r.RunningJobs()) > 0 {
		return false
	}
	now := r.now()
	if now.UnixNano() < r.remountNext.Load() {
		return false
	}
	attempt := r.remountTries.Add(1)
	r.Log.Warn("re-attaching the Nix store volume", "attempt", attempt, "cause", cause)
	if err := r.Remount(context.WithoutCancel(ctx)); err != nil {
		wait := min(remountBackoff<<min(attempt-1, remountShiftMax), remountBackoffMax)
		r.remountNext.Store(now.Add(wait).UnixNano())
		reason := fmt.Sprintf(
			"re-attaching the Nix store failed (attempt %d, next try in %s): %v",
			attempt, wait, err)
		r.remountFail.Store(&reason)
		r.Log.Error("re-attaching the Nix store volume failed", "attempt", attempt,
			"retry_in", wait, "error", err)
		return false
	}
	r.Log.Info("the Nix store volume is attached again", "attempt", attempt)
	return true
}

// remountOK forgets earlier re-attach failures once the preflight passes.
func (r *JobRunner) remountOK() {
	r.remountTries.Store(0)
	r.remountNext.Store(0)
	r.remountFail.Store(nil)
}
