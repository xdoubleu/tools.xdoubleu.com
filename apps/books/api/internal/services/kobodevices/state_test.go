package kobodevices_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services/kobodevices"
)

func TestDeviceLacksAndHashToken(t *testing.T) {
	id := uuid.New()
	now := time.Now()
	held := map[uuid.UUID]time.Time{id: now}
	//nolint:exhaustruct // only UpdatedAt matters
	newer := &domain.BookReadingState{UpdatedAt: now.Add(time.Second)}
	//nolint:exhaustruct // only UpdatedAt matters
	same := &domain.BookReadingState{UpdatedAt: now}

	assert.True(t, kobodevices.DeviceLacks(map[uuid.UUID]time.Time{}, id, nil))
	assert.True(t, kobodevices.DeviceLacks(held, id, newer))
	assert.False(t, kobodevices.DeviceLacks(held, id, same))
	assert.False(t, kobodevices.DeviceLacks(held, id, nil))

	assert.Equal(t,
		"2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824",
		kobodevices.HashToken("hello"))
}
