package service

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"syscall"
)

var errPagesStopped = errors.New("the page server stopped")

// runPages runs the page server until ctx is done. When it stops by itself, so
// does the container, and Docker starts both again.
func runPages(ctx context.Context, command []string) error {
	host, port, err := net.SplitHostPort(pagesAddress)
	if err != nil {
		return err
	}
	//nolint:gosec // the command is fixed in the app's own main
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	// Only what it needs: no database, no key.
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "NODE_ENV=production",
		"HOST=" + host, "PORT=" + port, "API_URL=http://" + apiAddress,
		// Public: every page for someone who is signed in has it.
		"POSTHOG_KEY=" + os.Getenv("POSTHOG_KEY"),
		"POSTHOG_HOST=" + os.Getenv("POSTHOG_HOST"),
		// How the Books page tells an installed helper it should update.
		"KOBO_GATEWAY_RELEASE=" + os.Getenv("KOBO_GATEWAY_RELEASE"),
	}
	// Not its list of requests, which has the links to polls in it: front keeps one.
	cmd.Stderr = os.Stderr
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = shutdownTimeout

	err = cmd.Run()
	if ctx.Err() != nil {
		return nil //nolint:nilerr // stopping it is what ended it
	}
	return errors.Join(errPagesStopped, err)
}
