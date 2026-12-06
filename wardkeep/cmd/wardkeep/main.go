// Command wardkeep serves the local board on the loopback interface.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"

	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/ui"
)

func main() {
	os.Exit(exitCode(context.Background(), os.Stdout, os.Stderr))
}

// exitCode runs the board until ctx ends or the process is interrupted, and
// reports the process's exit status.
func exitCode(ctx context.Context, out, errOut io.Writer) int {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	if err := run(ctx, out); err != nil {
		fmt.Fprintln(errOut, "wardkeep:", err)
		return 1
	}
	return 0
}

func run(ctx context.Context, out io.Writer) error {
	path, err := local.ConfigPath()
	if err != nil {
		return err
	}
	cfg, err := local.LoadConfig(path)
	if err != nil {
		return err
	}
	return local.Run(ctx, cfg, path, ui.FS(), out)
}
