package main

import (
	"embed"
	"fmt"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

// bundle holds the wardcase CLI `make build` builds at WardcaseVersion into
// embedded/wardcase; a plain `go build` leaves only the placeholder.
//
//go:embed all:embedded
var bundle embed.FS

// installWardcase writes the bundled CLI and puts `wardcase` on PATH, so a Mac with
// only Factory Runner can run it at the version this runner pulls images for.
// Best-effort: the runner works without it.
func (a *app) installWardcase() {
	data, _ := bundle.ReadFile("embedded/wardcase")
	a.linkWardcase(data)
}

func (a *app) linkWardcase(data []byte) {
	path, err := runner.InstallWardcase(a.home, data)
	if err == nil && path != "" {
		var link string
		if link, err = runner.LinkCommand(a.home, "wardcase", path); err == nil {
			fmt.Fprintln(a.stdout, "Command available as", link)
		}
	}
	if err != nil {
		fmt.Fprintln(a.stderr, "factory-runner:", err)
	}
}
