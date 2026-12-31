package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConfigFromEnvUsesPrefixedSteamKey(t *testing.T) {
	t.Setenv("STEAM_API_KEY", "old-key")
	t.Setenv("GAMES_STEAM_API_KEY", "games-key")
	t.Setenv("CONNECTIONS_ADDRESS", "http://connections:8002")
	t.Setenv("CONNECTIONS_KEY", "connections-key")

	got := configFromEnv()
	assert.Equal(t, "games-key", got.SteamAPIKey)
	assert.Equal(t, "http://connections:8002", got.ConnectionsAddress)
	assert.Equal(t, "connections-key", got.GamesConnectionsKey)
}
