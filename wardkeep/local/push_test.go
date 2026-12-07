//nolint:exhaustruct // fixtures set only the fields a case needs
package local_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/runner"
	"tools.xdoubleu.com/wardkeep/runner/jobapitest"
)

type fakeExec struct {
	out  string
	code int
	err  error
	argv []string
}

func (f *fakeExec) Exec(
	_ context.Context, argv []string, _ io.Reader, out io.Writer,
) (int, error) {
	f.argv = argv
	_, _ = io.WriteString(out, f.out)
	return f.code, f.err
}

func TestGHLoginReadsTheHostToken(t *testing.T) {
	ex := &fakeExec{out: "gho_abc\n"}
	got, err := local.GHLogin{Exec: ex}.Token(t.Context(), "o", "n")
	require.NoError(t, err)
	assert.Equal(t, "gho_abc", got)
	assert.Equal(t, []string{"gh", "auth", "token", "--hostname", "github.com"}, ex.argv)
}

func TestGHLoginWithoutALoginHasNoPush(t *testing.T) {
	for name, ex := range map[string]*fakeExec{
		"not logged in": {out: "not logged in", code: 1},
		"no gh":         {err: errors.New("not found")},
		"empty":         {out: "\n"},
		"noisy":         {out: "a b"},
	} {
		_, err := local.GHLogin{Exec: ex}.Token(t.Context(), "o", "n")
		require.ErrorIs(t, err, local.ErrNoPush, name)
		assert.True(t, runner.PushUnavailable(err), name)
	}
}

func TestJobAPIPushTokenComesFromTheHostLogin(t *testing.T) {
	f, _ := jobapitest.InProcess(t)
	jobAPI, ok := f.API.(*local.JobAPI)
	require.True(t, ok)
	api := jobAPI.WithPush(local.GHLogin{Exec: &fakeExec{out: "gho_abc"}})
	f.Queue(t)
	job, err := api.ClaimJob(t.Context(), f.Token, 1, "claude_code", "")
	require.NoError(t, err)

	got, err := api.GetPushToken(t.Context(), f.Token, job.ID)
	require.NoError(t, err)
	assert.Equal(t, "gho_abc", got)

	_, err = api.GetPushToken(t.Context(), f.Token, "not-a-job")
	require.Error(t, err)
	_, err = api.GetPushToken(t.Context(), "bad", job.ID)
	require.Error(t, err)
}
