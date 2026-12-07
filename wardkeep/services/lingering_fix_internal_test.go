package services

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/wardkeep/models"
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

func TestRepairTaskNamesThePullRequestBranchAndRequiresABuild(t *testing.T) {
	p := models.LingeringPullRequest{
		URL: "https://github.com/o/r/pull/3721", Branch: "fix/t1004-runner-jobs-off",
		HeadSHA: "abc", Reason: models.LingerConflicting, RepoID: uuid.Nil,
		Number: 3721, Lingering: true, Author: "xdoubleu",
	}
	body := newLingeringTask(models.Repo{
		ID: uuid.Nil, Owner: "", Name: "", DefaultBranch: "", TimeLimitMinutes: 0,
		AutoPickup: false, RequireReview: false, SentryProject: "", RedPRLabel: "",
		RedPRBranchPrefix: "", CreatedAt: time.Time{}, UpdatedAt: time.Time{},
	}, p, "k").Body
	for _, text := range []string{
		body, conflictPrompt(p.URL, "main", "abc"), ciPrompt(p.URL, "abc"),
	} {
		assert.Contains(t, text, "own head branch")
		assert.Contains(t, text, "go build ./...")
	}
	assert.Contains(t, body, "`fix/t1004-runner-jobs-off`")
}
