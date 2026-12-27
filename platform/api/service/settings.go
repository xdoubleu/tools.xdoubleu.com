package service

import (
	"errors"
	"fmt"
)

const minKeyLength = 32

var (
	errNoDatabase = errors.New("DB_DSN is missing")
	errWeakKey    = fmt.Errorf(
		"GATEWAY_KEY is missing or shorter than %d characters", minKeyLength,
	)
)

type settings struct {
	env, release, dsn, sentryDSN string
	// gatewayKey proves that a request comes from the gateway.
	gatewayKey string
}

// readSettings refuses to go on without a key: anyone who can reach the
// container could then say who they are.
func readSettings(env func(string) string) (settings, error) {
	set := settings{
		env:        env("ENV"),
		release:    env("RELEASE"),
		dsn:        env("DB_DSN"),
		sentryDSN:  env("SENTRY_DSN"),
		gatewayKey: env("GATEWAY_KEY"),
	}
	if set.dsn == "" {
		return set, errNoDatabase
	}
	if len(set.gatewayKey) < minKeyLength {
		return set, errWeakKey
	}
	return set, nil
}
