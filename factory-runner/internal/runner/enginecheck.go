package runner

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"
)

// engineCheckTimeout bounds each probe, so a hung Colima or gateway holds
// claims instead of the claim loop.
const engineCheckTimeout = 20 * time.Second

// EnginePreflight checks what OpenShell jobs stand on, so claims hold with a
// reason `status` shows when it is down: Colima's Docker engine, then the
// gateway (both run as services). gateway is the gateway's health call.
func EnginePreflight(
	exec Execer, gateway func(context.Context) error,
) func(context.Context) error {
	return func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, engineCheckTimeout)
		defer cancel()
		if exec != nil {
			var out bytes.Buffer
			code, err := exec.Exec(ctx, []string{"colima", "status"}, nil, &out)
			if err != nil || code != 0 {
				return fmt.Errorf(
					"the Colima engine is not running (start it with `colima start`)%s",
					detail(err, out.String()))
			}
		}
		if err := gateway(ctx); err != nil {
			return fmt.Errorf("the OpenShell gateway is down (check its LaunchAgent): %w",
				err)
		}
		return nil
	}
}

func detail(err error, out string) string {
	switch {
	case err != nil:
		return ": " + err.Error()
	case strings.TrimSpace(out) != "":
		return ": " + lastLine(out)
	}
	return ""
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
