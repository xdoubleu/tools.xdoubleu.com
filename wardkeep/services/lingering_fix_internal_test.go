package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPushableIsDependabotRenovateTheOwnerAndTheFactoryApp(t *testing.T) {
	for author, want := range map[string]bool{
		"dependabot[bot]":       true,
		"Renovate[bot]":         true,
		"XDoubleU":              true,
		"xdoubleu-factory[bot]": true,
		"stranger":              false,
		"someone-else[bot]":     false,
		"claude":                false,
		"":                      false,
	} {
		assert.Equal(t, want, pushable(author, "xdoubleu"), author)
	}
}

func TestMergeRefusedErrorCarriesGitHubsMessage(t *testing.T) {
	err := &MergeRefusedError{Message: "Base branch was modified."}
	assert.Equal(t, "merge refused: Base branch was modified.", err.Error())
}
