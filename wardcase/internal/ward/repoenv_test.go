package ward_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/wardcase/internal/ward"
)

func TestRepoOfOriginReadsTheRemote(t *testing.T) {
	for remote, want := range map[string]string{
		"https://github.com/xdoubleu/tools.xdoubleu.com.git\n": "xdoubleu/tools.xdoubleu.com",
		"git@github.com:xdoubleu/skills.git\n":                 "xdoubleu/skills",
		"https://github.com/xdoubleu/skills\n":                 "xdoubleu/skills",
		"https://example.com/elsewhere.git\n":                  "",
	} {
		git := func(context.Context, string, ...string) (string, error) {
			return remote, nil
		}
		assert.Equal(t, want, ward.RepoOfOrigin(context.Background(), git, "/wt"), remote)
	}
}

func TestRepoOfOriginIsEmptyWithoutAGitOrRemote(t *testing.T) {
	assert.Empty(t, ward.RepoOfOrigin(context.Background(), nil, "/wt"))
	noOrigin := func(context.Context, string, ...string) (string, error) {
		return "", errors.New("no origin")
	}
	assert.Empty(t, ward.RepoOfOrigin(context.Background(), noOrigin, "/wt"))
}
