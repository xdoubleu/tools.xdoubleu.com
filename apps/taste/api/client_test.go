package taste_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	taste "tools.xdoubleu.com/apps/taste/api"
	"tools.xdoubleu.com/apps/taste/api/internal/services"
	"tools.xdoubleu.com/apps/taste/api/internal/tastetest"
	"tools.xdoubleu.com/common/api/auth"
	"tools.xdoubleu.com/common/api/gate/gatetest"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
)

type body map[string]any

type apiClient struct {
	t   *testing.T
	url string
}

func serveApp(t *testing.T, app *taste.Taste) apiClient {
	t.Helper()
	ts := httptest.NewServer(gatetest.BuildMux(taste.Standalone{Taste: app}))
	t.Cleanup(ts.Close)
	return apiClient{t: t, url: ts.URL}
}

func newTestClient(t *testing.T, sources ...taste.Source) apiClient {
	t.Helper()
	return newTestClientAs(
		t, sharedmocks.NewMockedAdminAuthService(tastetest.UserID), sources...,
	)
}

func newTestClientAs(
	t *testing.T, authService auth.Service, sources ...taste.Source,
) apiClient {
	t.Helper()
	a := taste.NewInner(
		context.Background(),
		authService,
		logging.NewNopLogger(),
		tastetest.Cfg,
		tastetest.DB,
		tastetest.Family,
		tastetest.NewLLM(""),
		nil,
		tastetest.NoCatalogs(),
		sources...,
	)
	return serveApp(t, a)
}

func recsClient(
	t *testing.T, authService auth.Service, mail taste.EmailSender,
) (*taste.Taste, apiClient) {
	t.Helper()
	a := tastetest.RecsAppMail(t, authService, mail)
	return a, serveApp(t, a)
}

func showsClient(
	t *testing.T, uid string, client services.ShowCatalog,
) (*taste.Taste, apiClient) {
	t.Helper()
	clean := func() {
		_, err := tastetest.DB.Exec(context.Background(),
			"DELETE FROM podcasts.shows WHERE user_id = $1", uid)
		if err != nil {
			t.Fatal(err)
		}
	}
	clean()
	t.Cleanup(clean)
	a := tastetest.NewShowsApp(uid, client)
	return a, serveApp(t, a)
}

func (c apiClient) send(method, path string, in any) (int, string) {
	c.t.Helper()
	var sent io.Reader = http.NoBody
	if in != nil {
		raw, err := json.Marshal(in)
		require.NoError(c.t, err)
		sent = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(c.t.Context(), method, c.url+path, sent)
	require.NoError(c.t, err)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(c.t, err)
	return res.StatusCode, string(raw)
}

func (c apiClient) status(method, path string, in any) int {
	c.t.Helper()
	status, _ := c.send(method, path, in)
	return status
}

func wantAPI[T any](
	c apiClient, status int, method, path string, in any,
) T {
	c.t.Helper()
	got, raw := c.send(method, path, in)
	require.Equal(c.t, status, got, raw)
	var out T
	require.NoError(c.t, json.Unmarshal([]byte(raw), &out))
	return out
}

func readAPI[T any](c apiClient, path string) T {
	c.t.Helper()
	return wantAPI[T](c, http.StatusOK, http.MethodGet, path, nil)
}

func addShow(t *testing.T, c apiClient, id int64) {
	t.Helper()
	require.Equal(
		t, http.StatusCreated, c.status(http.MethodPost, "/shows", body{"itunesId": id}),
	)
}
