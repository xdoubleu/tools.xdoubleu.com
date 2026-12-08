// Command wardkeep is the whole local app: it serves the board on the loopback
// interface and runs jobs on this Mac. `wardkeep install` keeps it running from
// login as a LaunchAgent and `wardkeep uninstall` removes that.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"

	"tools.xdoubleu.com/wardcase/vm"
	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/ui"
)

func main() {
	os.Exit(exitCode(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

// exitCode runs the command args names until ctx ends or the process is
// interrupted, and reports the process's exit status. No args runs the board.
func exitCode(ctx context.Context, args []string, out, errOut io.Writer) int {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	if err := dispatch(ctx, args, out); err != nil {
		fmt.Fprintln(errOut, "wardkeep:", err)
		return 1
	}
	return 0
}

func dispatch(ctx context.Context, args []string, out io.Writer) error {
	switch {
	case len(args) == 0:
		return run(ctx, out)
	case len(args) == 1 && args[0] == "install":
		return agent(ctx, out, true)
	case len(args) == 1 && args[0] == "uninstall":
		return agent(ctx, out, false)
	default:
		return fmt.Errorf("unknown arguments %q; use install, uninstall or none", args)
	}
}

// agent installs or removes the LaunchAgent of this binary.
func agent(ctx context.Context, out io.Writer, install bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("find the home directory: %w", err)
	}
	execer := vm.OSExecer{BinDirs: nil}
	if !install {
		if err = local.UninstallLaunchAgent(ctx, execer, home, os.Getuid()); err != nil {
			return err
		}
		_, _ = fmt.Fprintln(out, "Wardkeep no longer starts at login.")
		return nil
	}
	binary, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find this binary: %w", err)
	}
	if err = local.InstallLaunchAgent(
		ctx, execer, home, binary, os.Getuid()); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out,
		"Wardkeep starts at login and is running at http://%s\n", local.DefaultAddr)
	return nil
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
