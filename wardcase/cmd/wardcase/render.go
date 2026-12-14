package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"tools.xdoubleu.com/wardcase/internal/ward"
)

const renderUsage = "usage: wardcase config render --target claude|opencode"

// renderConfig runs `wardcase config render`: the device's skills, plugins and MCP
// server names into a bare harness's project config of the current directory.
func renderConfig(
	ctx context.Context, home string, args []string, out, errOut io.Writer,
) int {
	flags := flag.NewFlagSet("render", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	target := flags.String("target", "", "claude or opencode")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 ||
		(*target != ward.RenderClaude && *target != ward.RenderOpenCode) {
		fmt.Fprintln(errOut, renderUsage)
		return exitUsage
	}
	cfg, err := ward.LoadConfig(ward.ConfigPath(home))
	if err != nil {
		fmt.Fprintln(errOut, "wardcase:", err)
		return 1
	}
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(errOut, "wardcase:", err)
		return 1
	}
	r := &ward.Runner{HostRun: nil,
		Box: nil, Secrets: nil, Config: cfg,
		StateDir: filepath.Join(home, ".local", "state", "wardcase"), TempDir: "",
		Git: ward.HostGit, GitEnv: nil, GH: nil, NewProxy: nil, In: nil, Out: out,
		Notes: errOut, Terminal: false, Ask: nil, Now: nil, Credentials: nil,
		MCPLogin: nil,
	}
	changed, err := r.RenderConfig(ctx, *target, dir)
	if err != nil {
		fmt.Fprintln(errOut, "wardcase:", err)
		return 1
	}
	if len(changed) == 0 {
		fmt.Fprintln(out, "Nothing to change.")
	}
	for _, f := range changed {
		fmt.Fprintln(out, "wrote", f)
	}
	return 0
}
