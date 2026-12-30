package service

import (
	"errors"
	"fmt"

	"tools.xdoubleu.com/platform/api/push"
)

const minKeyLength = 32

var (
	errNoDatabase = errors.New("DB_DSN is missing")
	errWeakKey    = fmt.Errorf(
		"GATEWAY_KEY is missing or shorter than %d characters", minKeyLength,
	)
	errSameAskerKey = errors.New("two apps have the same key")
	errWeakAskerKey = fmt.Errorf(
		"the key of an app is shorter than %d characters", minKeyLength,
	)
)

type settings struct {
	env, release, dsn, sentryDSN string
	// gatewayKey proves that a request comes from the gateway.
	gatewayKey string
	// askerKeys are the keys of the apps that may ask this one for data.
	askerKeys map[string]string
	// push is the VAPID configuration; disabled when empty.
	push push.Config
}

// readSettings refuses to go on without a key: anyone who can reach the
// container could then say who they are.
func readSettings(name string, env func(string) string) (settings, error) {
	set := settings{
		env:        env("ENV"),
		release:    env("RELEASE"),
		dsn:        env("DB_DSN"),
		sentryDSN:  env("SENTRY_DSN"),
		gatewayKey: env("GATEWAY_KEY"),
		askerKeys:  nil,
		push:       push.Config{PublicKey: "", PrivateKey: "", Subject: ""},
	}
	if set.dsn == "" {
		return set, errNoDatabase
	}
	if len(set.gatewayKey) < minKeyLength {
		return set, errWeakKey
	}
	var err error
	set.askerKeys, err = readAskerKeys(name, env)
	if err != nil {
		return set, err
	}
	set.push, err = push.ReadConfig(env)
	return set, err
}
