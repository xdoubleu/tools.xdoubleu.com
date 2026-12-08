package local

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"tools.xdoubleu.com/wardcase/session"
)

// KeychainService is the one Keychain namespace the product owns; every
// secret it keeps lives under it: runner token, provider keys and MCP sign-ins.
const KeychainService = "com.xdoubleu.tools.wardkeep"

// securityItemNotFound is `security`'s exit status for a missing item.
const securityItemNotFound = 44

// ErrNoSecret means the Keychain holds no such secret.
var ErrNoSecret = session.ErrNoSecret

// Keychain keeps secrets in the macOS login keychain through `security`.
type Keychain struct {
	run func(args ...string) (out []byte, code int, err error)
}

// NewKeychain returns the real keychain.
func NewKeychain() *Keychain {
	return &Keychain{run: runSecurity}
}

func runSecurity(args ...string) ([]byte, int, error) {
	out, err := exec.CommandContext(context.Background(), "security", args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out, exit.ExitCode(), err
	}
	return out, 0, err
}

// Get returns the named secret, or ErrNoSecret.
func (k *Keychain) Get(name string) (string, error) {
	out, code, err := k.run(
		"find-generic-password", "-s", KeychainService, "-a", name, "-w")
	if code == securityItemNotFound {
		return "", ErrNoSecret
	}
	if err != nil {
		return "", fmt.Errorf("read keychain: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// Set stores or replaces the named secret.
func (k *Keychain) Set(name, value string) error {
	_, _, err := k.run(
		"add-generic-password", "-U", "-s", KeychainService, "-a", name, "-w", value)
	if err != nil {
		return fmt.Errorf("write keychain: %w", err)
	}
	return nil
}

// Delete removes the named secret; one never stored is not an error.
func (k *Keychain) Delete(name string) error {
	_, code, err := k.run(
		"delete-generic-password", "-s", KeychainService, "-a", name)
	if code == securityItemNotFound {
		return nil
	}
	if err != nil {
		return fmt.Errorf("delete from keychain: %w", err)
	}
	return nil
}
