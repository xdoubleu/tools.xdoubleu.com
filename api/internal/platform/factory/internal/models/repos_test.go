package models_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

func TestRepoArchived(t *testing.T) {
	var repo models.Repo
	assert.False(t, repo.Archived())
	at := time.Now()
	repo.ArchivedAt = &at
	assert.True(t, repo.Archived())
}
