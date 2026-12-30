package testhelper

import (
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/config"
)

// NewTestConfig returns the standard integration-test config; callers apply
// app-specific overrides.
func NewTestConfig() config.Config {
	cfg := config.New(logging.NewNopLogger())
	cfg.Env = config.TestEnv
	cfg.Throttle = false
	// Unreachable Postgres keeps the default DSN, so tests without a database
	// still run and database tests fail at connect as before.
	if dsn, err := worktreeDSN(); err == nil {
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
