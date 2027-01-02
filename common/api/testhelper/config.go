package testhelper

import (
	"errors"

	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/kit/logging"
)

// configDSN picks the per-process test database, or keeps the default when
// Postgres itself is unreachable. A setup failure must not silently fall back
// to the shared admin database.
func configDSN(worktree func() (string, error)) (string, bool) {
	dsn, err := worktree()
	if err == nil {
		return dsn, true
	}
	if errors.Is(err, errWorktreeDBUnavailable) {
		return "", false
	}
	panic(err)
}

// NewTestConfig returns the standard integration-test config; callers apply
// app-specific overrides.
func NewTestConfig() config.Config {
	cfg := config.New(logging.NewNopLogger())
	cfg.Env = config.TestEnv
	cfg.Throttle = false
	// Unreachable Postgres keeps the default DSN, so tests without a database
	// still run and database tests fail at connect as before.
	if dsn, ok := configDSN(worktreeDSN); ok {
		cfg.DBDsn = dsn
	}
	// Disable the auth cache so role/access changes are seen immediately.
	cfg.AuthCacheTTL = 0
	cfg.DBMaxConns = TestDBMaxConns
	// A TASTE_OPENROUTER_API_KEY set on this machine would make
	// the taste "without key" tests non-hermetic; callers set a key explicitly.
	cfg.OpenRouterAPIKey = ""
	if cfg.JWTSecret == "" {
		cfg.JWTSecret = "test-jwt-secret-test-jwt-secret"
	}
	if cfg.OAuthHMACSecret == "" {
		cfg.OAuthHMACSecret = "test-oauth-hmac-secret-32-bytes!"
	}
	if cfg.EncryptionKey == "" {
		// 32 zero bytes: a valid crypto.Sealer key.
		cfg.EncryptionKey = "MDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDA="
	}
	return cfg
}
