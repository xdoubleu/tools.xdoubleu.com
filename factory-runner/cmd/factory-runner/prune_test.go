package main

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

type listExec struct{ calls int }

func (l *listExec) Exec(
	_ context.Context, _ []string, _ io.Reader, out io.Writer,
) (int, error) {
	l.calls++
	_, _ = io.WriteString(out, "[]")
	return 0, nil
}

func TestPruneImagesRunsOnlyForTheImplicitReleaseImage(t *testing.T) {
	old := WardcaseVersion
	t.Cleanup(func() { WardcaseVersion = old })
	cfg := runner.Config{
		Sandbox: "",
		Server:  "", Image: "", DataDir: "", GoModCache: "", NPMCache: "",
		BotEmail: "", Mode: "", MaxJobs: 0, OnLimit: "", FallbackModel: "", ChatOrder: nil,
		RoutineModel: "", RoutineURL: "",
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	WardcaseVersion = "abc"
	x := &listExec{calls: 0}
	pruneImages(context.Background(), cfg, x, log)
	assert.Positive(t, x.calls)

	WardcaseVersion = runner.DevRelease
	x = &listExec{calls: 0}
	pruneImages(context.Background(), cfg, x, log)
	assert.Zero(t, x.calls)
}
