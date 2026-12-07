package runner

import "errors"

// ErrNoSecret means a credential the runner injects has not been stored.
var ErrNoSecret = errors.New("secret not stored")

// DefaultBotEmail is the address commits carry until `config bot-email` sets the
// factory App's. It is on a reserved domain, so it matches no GitHub account.
const DefaultBotEmail = "factory-bot@users.invalid"

// On-limit choices.
const (
	OnLimitWait     = "wait"
	OnLimitFallback = "fallback"
	OnLimitRoutines = "routines"
)

// The prod-pentest test account's credentials, given only to that routine's job.
const (
	SecretPentestEmail    = "pentest-email"
	SecretPentestPassword = "pentest-password"
	SecretPentestTOTP     = "pentest-totp"
)

// PentestEnv maps each pentest secret to the env var the routine's job reads it from.
func PentestEnv() map[string]string {
	return map[string]string{ //nolint:gosec // env var names, not credentials
		SecretPentestEmail:    "PENTEST_EMAIL",
		SecretPentestPassword: "PENTEST_PASSWORD",
		SecretPentestTOTP:     "PENTEST_TOTP_SECRET",
	}
}
