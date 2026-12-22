package main

import (
	"context"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTheRunnersNameMeansTheRunnerSubcommand(t *testing.T) {
	assert.Equal(t, []string{"runner", "run"},
		cliArgs([]string{"/Applications/x/factory-runner", "run"}))
	assert.Equal(t, []string{"runner"},
		cliArgs([]string{"./factory-runner-darwin-arm64"}))
	assert.Equal(t, []string{"claude"}, cliArgs([]string{"wardcase", "claude"}))
}

func TestTheRunnerSubcommandReachesTheRunner(t *testing.T) {
	code := run(context.Background(), host{exec: nil, secrets: nil},
		[]string{"runner", "bogus"}, os.Stdin, io.Discard, io.Discard)

	assert.Equal(t, 2, code)
}
