package ward_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/internal/ward"
	"tools.xdoubleu.com/wardcase/vm"
)

func ghCred(jobs bool) ward.CredentialConfig {
	return ward.CredentialConfig{
		Name: "gh", Host: "api.github.com", Source: ward.SourceGH,
		Allow: nil, Deny: []string{"PUT /repos/*/*/pulls/*/merge"}, Jobs: jobs,
	}
}

type stubProvider struct {
	token    string
	err      error
	rejected int
}

func (s *stubProvider) Token(context.Context, ward.CredentialConfig) (string, error) {
	return s.token, s.err
}
func (s *stubProvider) Reject(ward.CredentialConfig) { s.rejected++ }

func credFixture(t *testing.T, p ward.CredentialProvider, jobs bool) *fixture {
	t.Helper()
	fx := newFixture(t, ward.OverflowOff, false)
	fx.r.Config.Credential = []ward.CredentialConfig{ghCred(jobs)}
	fx.r.Credentials = p
	return fx
}

func TestASignedInCredentialGetsARouteAndTheVMOnlyAPlaceholder(t *testing.T) {
	fx := credFixture(t, &stubProvider{token: "real-gh", err: nil, rejected: 0}, false)

	cfg, env := proxyConfig(t, fx, false)

	require.Len(t, cfg.Credentials, 1)
	assert.Equal(t, "api.github.com", cfg.Credentials[0].Host)
	assert.Equal(t, []string{"GET /**", "HEAD /**"}, cfg.Credentials[0].Allow,
		"reads only by default")
	assert.Equal(t, "gh", env[vm.CredentialsEnv])
	assert.Equal(t, vm.CredentialPlaceholder, env["GH_TOKEN"])
	for k, v := range env {
		assert.NotContains(t, v, "real-gh", k)
	}
	tok, err := cfg.Credentials[0].Token(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "real-gh", tok)
	cfg.Credentials[0].Rejected()
}

func TestACredentialWithoutASessionIsNamedAndTheRunGoesOn(t *testing.T) {
	p := &stubProvider{token: "", err: ward.ErrNotSignedIn, rejected: 0}
	fx := credFixture(t, p, false)

	cfg, env := proxyConfig(t, fx, false)

	assert.Empty(t, cfg.Credentials)
	assert.NotContains(t, env, "GH_TOKEN")
	assert.Contains(t, fx.notes.String(), "credential gh is not signed in")
}

func TestHeadlessRunsGetOnlyCredentialsMarkedForJobs(t *testing.T) {
	p := &stubProvider{token: "t", err: nil, rejected: 0}
	cfg, _ := proxyConfig(t, credFixture(t, p, false), true)
	assert.Empty(t, cfg.Credentials)

	cfg, _ = proxyConfig(t, credFixture(t, p, true), true)
	assert.Len(t, cfg.Credentials, 1)
}

func TestTheRepoFileNarrowsCredentials(t *testing.T) {
	for body, want := range map[string]int{
		"": 1, "credentials = [\"gh\"]\n": 1, "credentials = []\n": 0,
	} {
		fx := repoFixture(t, body)
		fx.r.Config.Credential = []ward.CredentialConfig{ghCred(true)}
		fx.r.Credentials = &stubProvider{token: "t", err: nil, rejected: 0}
		cfg, _ := proxyConfig(t, fx, false)
		assert.Len(t, cfg.Credentials, want, body)
	}

	fx := repoFixture(t, "credentials = [\"gh\", \"vault\"]\n")
	fx.r.Config.Credential = []ward.CredentialConfig{ghCred(true)}
	fx.r.Credentials = &stubProvider{token: "t", err: nil, rejected: 0}
	proxyConfig(t, fx, false)
	assert.Contains(t, fx.notes.String(), "repo lists credential vault")
}

func TestTheHostProviderReadsGHOnceAndAgainAfterARejection(t *testing.T) {
	calls := 0
	run := func(_ context.Context, name string, args ...string) (string, error) {
		calls++
		assert.Equal(t, "gh", name)
		assert.Equal(t, []string{"auth", "token", "--hostname", "github.com"}, args)
		return "tok\n", nil
	}
	p := ward.NewHostCLIProvider(run)
	c := ghCred(false)

	for range 2 {
		tok, err := p.Token(context.Background(), c)
		require.NoError(t, err)
		assert.Equal(t, "tok", tok)
	}
	assert.Equal(t, 1, calls)
	p.Reject(c)
	_, err := p.Token(context.Background(), c)
	require.NoError(t, err)
	assert.Equal(t, 2, calls)
}

func TestTheHostProviderReportsAMissingSession(t *testing.T) {
	p := ward.NewHostCLIProvider(func(context.Context, string, ...string) (string, error) {
		return "", errors.New("not logged in")
	})

	_, err := p.Token(context.Background(), ghCred(false))

	require.ErrorIs(t, err, ward.ErrNotSignedIn)
	_, err = p.Token(context.Background(), ward.CredentialConfig{
		Name: "x", Host: "h", Source: "other", Allow: nil, Deny: nil, Jobs: false,
	})
	require.ErrorContains(t, err, "unknown source")
}

func TestCredentialConfigIsValidated(t *testing.T) {
	const gh = "[[credential]]\nname='a'\nhost='h'\nsource='gh'\n"
	for toml, want := range map[string]string{
		"[[credential]]\nname='Bad'\nhost='h'\nsource='gh'\n":  "not a name",
		"[[credential]]\nname='a'\nhost='h/x'\nsource='gh'\n":  "bare host",
		"[[credential]]\nname='a'\nhost='h'\nsource='vault'\n": "source",
		gh + "allow=['GET']\n":                                 "rule",
		gh + gh:                                                "twice",
	} {
		path := filepath.Join(t.TempDir(), "config.toml")
		require.NoError(t, os.WriteFile(path, []byte(toml), 0o600))
		_, err := ward.LoadConfig(path)
		require.ErrorContains(t, err, want)
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte(
		"[[credential]]\nname='gh'\nhost='api.github.com'\nsource='gh'\n"+
			"deny=['PUT /repos/*/*/pulls/*/merge']\njobs=true\n"), 0o600))
	cfg, err := ward.LoadConfig(path)
	require.NoError(t, err)
	assert.Equal(t, "api.github.com", cfg.Credential[0].Host)
}

func TestAChatGetsCredentialsToo(t *testing.T) {
	sf, _ := chatFixture(t)
	sf.f.r.Config.Credential = []ward.CredentialConfig{ghCred(true)}
	sf.f.r.Credentials = &stubProvider{token: "t", err: nil, rejected: 0}

	_, err := sf.f.r.OpenChat(context.Background(), chatRequest(sf, newEvents()))

	require.NoError(t, err)
	env := sf.f.box.runs[0].spec.Env
	assert.Equal(t, "gh", env[vm.CredentialsEnv])
	assert.Equal(t, vm.CredentialPlaceholder, env["GH_TOKEN"])
}

func TestASessionNamesTheCredentialsItRanWithout(t *testing.T) {
	sf := newSessionFixture(t)
	sf.f.r.Credentials = &stubProvider{token: "", err: ward.ErrNotSignedIn, rejected: 0}
	req := sf.request("agent/cred")
	req.Credentials = []ward.CredentialConfig{ghCred(true)}

	res, err := sf.f.r.RunSession(context.Background(), req)

	require.NoError(t, err)
	assert.Equal(t, []string{"gh"}, res.MissingCredentials)
	assert.NotContains(t, sf.f.box.runs[0].spec.Env, "GH_TOKEN")
	assert.Contains(t, sf.f.notes.String(), "credential gh is not signed in")
}

func TestTheHostProviderSaysWhenGHIsNotFoundNotThatItHasNoSession(t *testing.T) {
	p := ward.NewHostCLIProvider(func(context.Context, string, ...string) (string, error) {
		return "", ward.ErrCLINotFound
	})

	_, err := p.Token(context.Background(), ghCred(false))

	require.ErrorIs(t, err, ward.ErrCLINotFound)
	assert.NotErrorIs(t, err, ward.ErrNotSignedIn)
}

func TestAMissingGHIsNamedWithThePathSearchedNotAsNoSession(t *testing.T) {
	p := &stubProvider{
		token: "", rejected: 0,
		err: fmt.Errorf("gh %w (searched /usr/bin:/bin)", ward.ErrCLINotFound),
	}
	fx := credFixture(t, p, false)

	cfg, _ := proxyConfig(t, fx, false)

	assert.Empty(t, cfg.Credentials)
	assert.Contains(t, fx.notes.String(), "searched /usr/bin:/bin")
	assert.NotContains(t, fx.notes.String(), "not signed in")
	_, missing := ward.CredentialRoutes(context.Background(), fx.r.Config.Credential,
		p, false)
	assert.Equal(t, []string{"gh"}, missing)
}

func TestOnlyASandboxThatClonesForItselfGetsTheGitRoute(t *testing.T) {
	var egress vm.EgressConfig
	var r ward.Runner
	r.Box = &vm.OpenShellSandbox{ //nolint:exhaustruct // a box
	}
	r.AddHostGitForTest(&egress)
	require.Len(t, egress.Credentials, 1)
	assert.Equal(t, "git", egress.Credentials[0].Name)

	var other vm.EgressConfig
	r.Box = nil
	r.AddHostGitForTest(&other)
	assert.Empty(t, other.Credentials)
}
