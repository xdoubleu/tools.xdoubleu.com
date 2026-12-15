package vm

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// hostGitToken is the HTTP Basic credential the host's own git has for
// github.com, which the git route hands to a sandbox that clones for itself.
func hostGitToken(ctx context.Context) (string, error) {
	//nolint:gosec // fixed arguments
	cmd := exec.CommandContext(ctx, "git", "credential", "fill")
	cmd.Stdin = strings.NewReader("protocol=https\nhost=github.com\n\n")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("the host has no git credential for github.com: %w", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if pass, ok := strings.CutPrefix(line, "password="); ok && pass != "" {
			return "Basic " + base64.StdEncoding.EncodeToString(
				[]byte("x-access-token:"+pass)), nil
		}
	}
	return "", errors.New("the host has no git credential for github.com")
}

// HostGitRoute lets a sandbox fetch (never push) from GitHub through the proxy
// with the host's git credential at /cred-git/.
func HostGitRoute() CredentialRoute {
	return CredentialRoute{
		Name: "git", Host: "github.com", Token: hostGitToken, Rejected: nil,
		Allow: []string{"GET /**/info/refs", "POST /**/git-upload-pack"}, Deny: nil,
	}
}
