package runner_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func TestSecretsAreStoredUnderTheirOwnKeychainAccounts(t *testing.T) {
	var calls [][]string
	k := runner.NewKeychainWith(func(args ...string) ([]byte, int, error) {
		calls = append(calls, args)
		if args[0] == "find-generic-password" {
			return []byte("  value-1\n"), 0, nil
		}
		return nil, 0, nil
	})

	require.NoError(t, k.SetSecret(runner.SecretClaude, "tok"))
	require.NoError(t, k.SetSecret(runner.SecretOpenRouter, "key"))
	got, err := k.GetSecret(runner.SecretClaude)
	require.NoError(t, err)

	assert.Equal(t, "value-1", got, "whitespace around the stored value is dropped")
	assert.Contains(t, strings.Join(calls[0], " "), "-a secret-claude")
	assert.Contains(t, strings.Join(calls[1], " "), "-a secret-openrouter")
	assert.NotContains(t, strings.Join(calls[0], " "), "device-token")
}

func TestAMissingSecretNamesTheCommandThatStoresIt(t *testing.T) {
	k := runner.NewKeychainWith(func(...string) ([]byte, int, error) {
		return nil, 44, errors.New("not found")
	})
	_, err := k.GetSecret(runner.SecretOpenRouter)
	require.ErrorIs(t, err, runner.ErrNoSecret)
	assert.Contains(t, err.Error(), "factory-runner config secret openrouter")
}

func TestEmptyAndBrokenKeychainAnswersAreErrors(t *testing.T) {
	empty := runner.NewKeychainWith(func(...string) ([]byte, int, error) {
		return []byte("\n"), 0, nil
	})
	_, err := empty.GetSecret(runner.SecretClaude)
	require.ErrorIs(t, err, runner.ErrNoSecret)

	broken := runner.NewKeychainWith(func(...string) ([]byte, int, error) {
		return nil, 1, errors.New("keychain locked")
	})
	_, err = broken.GetSecret(runner.SecretClaude)
	require.ErrorContains(t, err, "read keychain")
	require.ErrorContains(t, broken.SetSecret(runner.SecretClaude, "x"), "write keychain")
}

func TestOnlyTheTwoKnownSecretsAndOneLineValuesAreAccepted(t *testing.T) {
	var ran bool
	k := runner.NewKeychainWith(func(...string) ([]byte, int, error) {
		ran = true
		return nil, 0, nil
	})
	_, err := k.GetSecret("device-token")
	require.ErrorContains(t, err, "unknown secret")
	require.ErrorContains(t, k.SetSecret("github", "x"), "unknown secret")
	require.Error(t, k.SetSecret(runner.SecretClaude, ""))
	require.Error(t, k.SetSecret(runner.SecretClaude, "a\nb"))
	assert.False(t, ran, "nothing reached the keychain")
}
