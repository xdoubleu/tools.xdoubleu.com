package auth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/platform/api/domain"
)

func testUser(id string) domain.User {
	return domain.User{
		ID:          id,
		Email:       id + "@example.com",
		Role:        domain.RoleUser,
		AppAccess:   []string{},
		WriteAccess: []string{},
		PrincipalID: "",
		HasMFA:      false,
		DisplayName: "",
		Program:     false,
	}
}

func TestUserCacheHit(t *testing.T) {
	c := newUserCache(time.Minute)
	c.set("token", testUser("u1"))

	got, ok := c.get("token")
	assert.True(t, ok)
	assert.Equal(t, "u1", got.ID)
}

func TestUserCacheMiss(t *testing.T) {
	c := newUserCache(time.Minute)

	_, ok := c.get("unknown")
	assert.False(t, ok)
}

func TestUserCacheExpiry(t *testing.T) {
	c := newUserCache(time.Nanosecond)
	c.set("token", testUser("u1"))

	time.Sleep(time.Millisecond)

	_, ok := c.get("token")
	assert.False(t, ok)
}

func TestUserCacheDisabled(t *testing.T) {
	c := newUserCache(0)
	c.set("token", testUser("u1"))

	_, ok := c.get("token")
	assert.False(t, ok)
}

func TestUserCacheEvict(t *testing.T) {
	c := newUserCache(time.Minute)
	c.set("token", testUser("u1"))
	c.evict("token")

	_, ok := c.get("token")
	assert.False(t, ok)
}

func TestUserCacheClear(t *testing.T) {
	c := newUserCache(time.Minute)
	c.set("t1", testUser("u1"))
	c.set("t2", testUser("u2"))
	c.clear()

	_, ok1 := c.get("t1")
	_, ok2 := c.get("t2")
	assert.False(t, ok1)
	assert.False(t, ok2)
}

func TestUserCacheSweepEvictsExpiredKeepsLive(t *testing.T) {
	c := newUserCache(time.Minute)
	clock := time.Now()
	c.now = func() time.Time { return clock }
	c.lastSweep = clock

	c.set("expired", testUser("u1"))
	clock = clock.Add(cacheSweepInterval - 30*time.Second)
	c.set("recent", testUser("u2"))
	assert.Len(t, c.entries, 2, "no sweep before the interval elapses")

	clock = clock.Add(30 * time.Second)
	c.set("new", testUser("u3"))

	assert.NotContains(t, c.entries, "expired")
	assert.Contains(t, c.entries, "recent")
	assert.Contains(t, c.entries, "new")
}
