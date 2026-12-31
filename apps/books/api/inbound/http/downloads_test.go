package http_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
)

type fakeUpdateFeed struct {
	mu     sync.Mutex
	assets map[string]string
	err    error
}

func (f *fakeUpdateFeed) Open(
	_ context.Context, name string,
) (io.ReadCloser, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, 0, f.err
	}
	body, ok := f.assets[name]
	if !ok {
		return nil, 0, domain.ErrUpdateAssetNotFound
	}
	return io.NopCloser(strings.NewReader(body)), int64(len(body)), nil
}

func (f *fakeUpdateFeed) set(assets map[string]string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.assets = assets
	f.err = err
}

//nolint:gochecknoglobals // one fake feed for the package's appOf helper
var updates = &fakeUpdateFeed{mu: sync.Mutex{}, assets: nil, err: nil}

func TestKoboGatewayDownloadsStreamReleaseAssets(t *testing.T) {
	c := newClient(t)
	updates.set(map[string]string{
		"kobo-gateway.dmg":         "dmg-bytes",
		"appcast.xml":              "<rss/>",
		"KoboGateway-42.zip":       "zip-bytes",
		"kobo-gateway-release.txt": "abc123\n",
	}, nil)

	dmg := c.getRaw("/kobo-gateway/downloads/kobo-gateway.dmg")
	require.Equal(t, ok, dmg.status)
	assert.Equal(t, "dmg-bytes", dmg.body)
	assert.Equal(t, "application/x-apple-diskimage", dmg.header.Get("Content-Type"))
	assert.Contains(t, dmg.header.Get("Content-Disposition"), "kobo-gateway.dmg")
	assert.Equal(t, "9", dmg.header.Get("Content-Length"))
	assert.Equal(t, "private, max-age=300", dmg.header.Get("Cache-Control"))

	feed := c.getRaw("/kobo-gateway/downloads/appcast.xml")
	require.Equal(t, ok, feed.status)
	assert.Equal(t, "<rss/>", feed.body)
	assert.Contains(t, feed.header.Get("Content-Type"), "xml")

	zip := c.getRaw("/kobo-gateway/downloads/KoboGateway-42.zip")
	require.Equal(t, ok, zip.status)
	assert.Equal(t, "application/zip", zip.header.Get("Content-Type"))

	release := c.getRaw("/kobo-gateway/downloads/kobo-gateway-release.txt")
	require.Equal(t, ok, release.status)
	assert.Contains(t, release.header.Get("Content-Type"), "text/plain")
}

func TestKoboGatewayDownloadsRefuseUnknownAndUnavailableAssets(t *testing.T) {
	c := newClient(t)
	updates.set(map[string]string{"appcast.xml": "<rss/>"}, nil)
	assert.Equal(t, unknown, c.status(get, "/kobo-gateway/downloads/secret.txt", nil))
	assert.Equal(t, unknown,
		c.status(get, "/kobo-gateway/downloads/KoboGateway-x.zip", nil))
	assert.Equal(t, unknown,
		c.status(get, "/kobo-gateway/downloads/KoboGateway-42.exe", nil))
	assert.Equal(t, unknown, c.status(get, "/kobo-gateway/downloads/missing.zip", nil))

	updates.set(nil, errors.New("github is down"))
	assert.Equal(t, 502, c.status(get, "/kobo-gateway/downloads/appcast.xml", nil))
	updates.set(nil, nil)
}
