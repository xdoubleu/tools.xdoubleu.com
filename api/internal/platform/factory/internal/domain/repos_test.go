package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

func TestRepoArchived(t *testing.T) {
	var repo domain.Repo
	assert.False(t, repo.Archived())
	at := time.Now()
	repo.ArchivedAt = &at
	assert.True(t, repo.Archived())
}
