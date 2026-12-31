package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSettingsFromEnvUsesBooksBucketNames(t *testing.T) {
	t.Setenv("R2_ACCOUNT_ID", "old-account")
	t.Setenv("R2_ACCESS_KEY_ID", "old-key")
	t.Setenv("R2_SECRET_ACCESS_KEY", "old-secret")
	t.Setenv("R2_BUCKET", "old-bucket")
	t.Setenv("BOOKS_R2_ENDPOINT", "https://account.r2.cloudflarestorage.com")
	t.Setenv("BOOKS_R2_ACCESS_KEY_ID", "books-key")
	t.Setenv("BOOKS_R2_SECRET_ACCESS_KEY", "books-secret")
	t.Setenv("BOOKS_R2_BUCKET", "books")
	t.Setenv("HARDCOVER_API_KEY", "old-hardcover")
	t.Setenv("BOOKS_HARDCOVER_API_KEY", "hardcover")

	got := settingsFromEnv()
	assert.Equal(t, "https://account.r2.cloudflarestorage.com", got.R2Endpoint)
	assert.Equal(t, "books-key", got.R2AccessKeyID)
	assert.Equal(t, "books-secret", got.R2SecretKey)
	assert.Equal(t, "books", got.R2Bucket)
	assert.Equal(t, "hardcover", got.HardcoverAPIKey)
}
