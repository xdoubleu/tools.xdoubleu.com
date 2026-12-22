package runnercli

import (
	"fmt"

	"tools.xdoubleu.com/wardcase/internal/runner"
)

// linkWardcase puts `wardcase` on PATH, linked to the runner's own binary: called by
// that name it is the sandbox CLI. Best-effort: the runner works without it.
func (a *app) linkWardcase(binary string) {
	link, err := runner.LinkCommand(a.home, "wardcase", binary)
	if err != nil {
		fmt.Fprintln(a.stderr, "factory-runner:", err)
		return
	}
	fmt.Fprintln(a.stdout, "Command available as", link)
}
