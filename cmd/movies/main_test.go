package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConfigFromEnvUsesPrefixedTMDBKey(t *testing.T) {
	t.Setenv("TMDB_API_KEY", "old-key")
	t.Setenv("MOVIES_TMDB_API_KEY", "movies-key")

	assert.Equal(t, "movies-key", configFromEnv().TMDBAPIKey)
}
