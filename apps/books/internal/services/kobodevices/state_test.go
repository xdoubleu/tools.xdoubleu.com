package kobodevices

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/internal/domain"
	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/kit/logging"
)

func TestDeviceLacksAndHashToken(t *testing.T) {
	id := uuid.New()
	now := time.Now()
	held := map[uuid.UUID]time.Time{id: now}
	//nolint:exhaustruct // only UpdatedAt matters
	newer := &domain.BookReadingState{UpdatedAt: now.Add(time.Second)}
	//nolint:exhaustruct // only UpdatedAt matters
	same := &domain.BookReadingState{UpdatedAt: now}

	assert.True(t, DeviceLacks(map[uuid.UUID]time.Time{}, id, nil))
	assert.True(t, DeviceLacks(held, id, newer))
	assert.False(t, DeviceLacks(held, id, same))
	assert.False(t, DeviceLacks(held, id, nil))

	assert.Equal(t,
		"2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824",
		HashToken("hello"))
}
