package local

import (
	"bytes"
	"context"
	"strings"

	"tools.xdoubleu.com/wardkeep/runner"
)

// ErrNoPush is what GetPushToken returns when no credentials can push: the job's
// work stays in its clone and the task goes to Needs you.
var ErrNoPush = &runner.Error{
	Code:    "failed_precondition",
	Message: "no GitHub login to push with",
}

// PushCredentials gives the token a job's branch is pushed and its pull request
// opened with. It stays on the host: the VM never sees it. It returns ErrNoPush
// when it has none.
type PushCredentials interface {
	Token(ctx context.Context, owner, repo string) (string, error)
}

// GHLogin is the host's `gh` login, read at push time.
type GHLogin struct {
	Exec runner.Execer
}

var _ PushCredentials = GHLogin{Exec: nil}

// Token implements PushCredentials.
func (g GHLogin) Token(ctx context.Context, _, _ string) (string, error) {
	var out bytes.Buffer
	code, err := g.Exec.Exec(
		ctx, []string{"gh", "auth", "token", "--hostname", "github.com"}, nil, &out)
	token := strings.TrimSpace(out.String())
	if err != nil || code != 0 || token == "" || strings.ContainsAny(token, " \t\r\n") {
		return "", ErrNoPush
	}
	return token, nil
}
