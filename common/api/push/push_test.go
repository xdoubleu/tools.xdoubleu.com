package push_test

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/logging"
	"tools.xdoubleu.com/common/api/push"
	"tools.xdoubleu.com/common/api/testhelper"
)

type fakeStore struct {
	subs    map[string]push.Subscription
	deleted []string
}

func newFakeStore() *fakeStore {
	return &fakeStore{subs: map[string]push.Subscription{}, deleted: nil}
}

func (s *fakeStore) Save(_ context.Context, sub push.Subscription) error {
	s.subs[sub.UserID+"|"+sub.Endpoint] = sub
	return nil
}

func (s *fakeStore) Delete(_ context.Context, userID, endpoint string) error {
	s.deleted = append(s.deleted, endpoint)
	delete(s.subs, userID+"|"+endpoint)
	return nil
}

func (s *fakeStore) List(
	_ context.Context, userID string,
) ([]push.Subscription, error) {
	var out []push.Subscription
	for _, sub := range s.subs {
		if sub.UserID == userID {
			out = append(out, sub)
		}
	}
	return out, nil
}

func (s *fakeStore) ListAll(_ context.Context) ([]push.Subscription, error) {
	out := make([]push.Subscription, 0, len(s.subs))
	for _, sub := range s.subs {
		out = append(out, sub)
	}
	return out, nil
}

type fakeSender struct {
	err       error
	sent      []push.Notification
	perDevice map[string]error
}

func (s *fakeSender) Send(
	_ context.Context, sub push.Subscription, n push.Notification,
) error {
	if s.perDevice[sub.Endpoint] != nil {
		return s.perDevice[sub.Endpoint]
	}
	if s.err != nil {
		return s.err
	}
	s.sent = append(s.sent, n)
	return nil
}

const endpoint = "https://push.example/abc"

func validInput() push.Input {
	return push.Input{
		Endpoint: endpoint, P256dh: "BOrb1mkey", Auth: "auth-secret",
	}
}

func TestConfigIsOffOrNeedsEveryVariable(t *testing.T) {
	t.Parallel()
	none := map[string]string{}
	cfg, err := push.ReadConfig(func(key string) string { return none[key] })
	require.NoError(t, err)
	assert.False(t, cfg.Enabled())

	full := map[string]string{
		"WEB_PUSH_VAPID_PUBLIC_KEY":  "public",
		"WEB_PUSH_VAPID_PRIVATE_KEY": "private",
		"WEB_PUSH_SUBJECT":           "mailto:me@example.com",
	}
	cfg, err = push.ReadConfig(func(key string) string { return full[key] })
	require.NoError(t, err)
	assert.True(t, cfg.Enabled())

	partial := map[string]string{"WEB_PUSH_VAPID_PUBLIC_KEY": "public"}
	_, err = push.ReadConfig(func(key string) string { return partial[key] })
	require.Error(t, err)

	full["WEB_PUSH_SUBJECT"] = "me@example.com"
	_, err = push.ReadConfig(func(key string) string { return full[key] })
	require.Error(t, err)
}

func TestSubscribeValidatesAndStores(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	svc := push.NewService(store, newSender(), "pub", logging.NewNopLogger())
	require.ErrorIs(t, svc.Subscribe(t.Context(), "u1", validInput()), nil)
	require.Len(t, store.subs, 1)

	for name, in := range map[string]push.Input{
		"http":      {Endpoint: "http://push.example/a", P256dh: "k", Auth: "a"},
		"no host":   {Endpoint: "https://", P256dh: "k", Auth: "a"},
		"no key":    {Endpoint: endpoint, P256dh: "", Auth: "a"},
		"bad key":   {Endpoint: endpoint, P256dh: "k!", Auth: "a"},
		"long auth": {Endpoint: endpoint, P256dh: "k", Auth: strings.Repeat("a", 600)},
	} {
		err := svc.Subscribe(t.Context(), "u1", in)
		assert.ErrorIs(t, err, push.ErrInvalidSubscription, name)
	}

	off := push.NewService(store, nil, "", logging.NewNopLogger())
	assert.ErrorIs(
		t, off.Subscribe(t.Context(), "u1", validInput()), push.ErrNotConfigured,
	)
}

func TestNotifyPrunesGoneAndSurvivesFailures(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	sender := &fakeSender{err: nil, sent: nil, perDevice: map[string]error{
		"https://push.example/gone": push.ErrGone,
		"https://push.example/bad":  errors.New("boom"),
	}}
	svc := push.NewService(store, sender, "pub", logging.NewNopLogger())
	for _, ep := range []string{
		"https://push.example/good", "https://push.example/gone", "https://push.example/bad",
	} {
		in := validInput()
		in.Endpoint = ep
		require.NoError(t, svc.Subscribe(t.Context(), "u1", in))
	}
	sent, err := svc.Notify(t.Context(), "u1", note("  ", "hi"))
	require.NoError(t, err)
	assert.Equal(t, 1, sent)
	assert.Equal(t, []string{"https://push.example/gone"}, store.deleted)
	require.Len(t, sender.sent, 1)
	assert.Equal(t, "Notification", sender.sent[0].Title)

	// Only failing devices: an error comes back.
	sender.perDevice["https://push.example/good"] = errors.New("down")
	_, err = svc.Notify(t.Context(), "u1", note("x", ""))
	require.Error(t, err)

	off := push.NewService(store, nil, "", logging.NewNopLogger())
	_, err = off.Notify(t.Context(), "u1", note("x", ""))
	assert.ErrorIs(t, err, push.ErrNotConfigured)
}

func TestNotifyAllReachesEveryUser(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	sender := newSender()
	svc := push.NewService(store, sender, "pub", logging.NewNopLogger())
	for _, user := range []string{"u1", "u2"} {
		in := validInput()
		in.Endpoint = endpoint + "/" + user
		require.NoError(t, svc.Subscribe(t.Context(), user, in))
	}
	sent, err := svc.NotifyAll(t.Context(), note("Urgent", "down"))
	require.NoError(t, err)
	assert.Equal(t, 2, sent)
	require.Len(t, sender.sent, 2)

	off := push.NewService(store, nil, "", logging.NewNopLogger())
	_, err = off.NotifyAll(t.Context(), note("x", ""))
	assert.ErrorIs(t, err, push.ErrNotConfigured)
}

func TestUnsubscribeDeletesOnlyOwnSubscription(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	svc := push.NewService(store, newSender(), "pub", logging.NewNopLogger())
	require.NoError(t, svc.Subscribe(t.Context(), "u1", validInput()))
	require.NoError(t, svc.Unsubscribe(t.Context(), "u1", endpoint))
	assert.Empty(t, store.subs)
}

func newSender() *fakeSender {
	return &fakeSender{err: nil, sent: nil, perDevice: nil}
}

func note(title, body string) push.Notification {
	return push.Notification{Title: title, Body: body, URL: "", Tag: ""}
}

type signedIn struct{ user domain.User }

func (s signedIn) TemplateAccess(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		next(w, r.WithContext(
			context.WithValue(r.Context(), constants.UserContextKey, s.user),
		))
	}
}

func serve(t *testing.T, svc *push.Service) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	router := gate.New(mux, logging.NewNopLogger(),
		signedIn{user: domain.User{
			ID: "u1", Role: domain.RoleUser, Email: "", WriteAccess: nil,
			AppAccess: []string{access.Of("food").Users},
			Groups:    []string{access.Of("food").Users}, PrincipalID: "",
			HasMFA: false, DisplayName: "",
		}},
		access.Of("food"))
	svc.Routes(router)
	return mux
}

func jsonRequest(method, path string, body []byte) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func TestRoutesServeConfigSubscribeTestAndUnsubscribe(t *testing.T) {
	t.Parallel()
	store := newFakeStore()
	svc := push.NewService(store, newSender(), "pub", logging.NewNopLogger())
	h := serve(t, svc)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/push/config", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var config struct {
		Enabled   bool   `json:"enabled"`
		PublicKey string `json:"publicKey"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &config))
	assert.True(t, config.Enabled)
	assert.Equal(t, "pub", config.PublicKey)

	body, _ := json.Marshal(validInput())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, jsonRequest(http.MethodPost, "/push/subscriptions", body))
	require.Equal(t, http.StatusNoContent, rec.Code)
	require.Len(t, store.subs, 1)

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/push/test", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"sent":1`)

	body, _ = json.Marshal(map[string]string{"endpoint": endpoint})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, jsonRequest(http.MethodPost, "/push/unsubscribe", body))
	require.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, store.subs)

	bad, _ := json.Marshal(push.Input{Endpoint: "http://x", P256dh: "k", Auth: "a"})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, jsonRequest(http.MethodPost, "/push/subscriptions", bad))
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)

	off := serve(t, push.NewService(store, nil, "", logging.NewNopLogger()))
	rec = httptest.NewRecorder()
	off.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/push/test", nil))
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
}

func TestPostgresStoreRoundTrip(t *testing.T) {
	pool := testhelper.ConnectTestDB(testhelper.NewTestConfig().DBDsn)
	require.NoError(t, push.Migrate(t.Context(), pool))
	store := push.NewPostgresStore(pool)
	userID := "push-test-user"
	require.NoError(t, store.Delete(t.Context(), userID, endpoint))
	t.Cleanup(func() {
		_ = store.Delete(context.Background(), userID, endpoint)
		_ = store.Delete(context.Background(), userID, "https://push.example/two")
	})

	sub := push.Subscription{
		UserID: userID, Endpoint: endpoint, P256dh: "key", Auth: "auth",
		CreatedAt: time.Time{},
	}
	require.NoError(t, store.Save(t.Context(), sub))
	sub.P256dh = "key2"
	require.NoError(t, store.Save(t.Context(), sub))
	sub2 := push.Subscription{
		UserID: userID, Endpoint: "https://push.example/two", P256dh: "k",
		Auth: "a", CreatedAt: time.Time{},
	}
	require.NoError(t, store.Save(t.Context(), sub2))

	got, err := store.List(t.Context(), userID)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "key2", got[0].P256dh)

	all, err := store.ListAll(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, userID, all[0].UserID)

	require.NoError(t, store.Delete(t.Context(), userID, endpoint))
	got, err = store.List(t.Context(), userID)
	require.NoError(t, err)
	require.Len(t, got, 1)
}

func TestWebPushSenderReportsStatus(t *testing.T) {
	t.Parallel()
	privateKey, publicKey, err := webpush.GenerateVAPIDKeys()
	require.NoError(t, err)
	sender := push.NewWebPushSender(push.Config{
		PublicKey: publicKey, PrivateKey: privateKey,
		Subject: "mailto:me@example.com",
	})

	curve := ecdh.P256()
	device, err := curve.GenerateKey(rand.Reader)
	require.NoError(t, err)
	auth := make([]byte, 16)
	_, err = rand.Read(auth)
	require.NoError(t, err)

	status := http.StatusCreated
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
		},
	))
	t.Cleanup(server.Close)

	sub := push.Subscription{
		UserID: "u1", Endpoint: server.URL,
		P256dh:    base64.RawURLEncoding.EncodeToString(device.PublicKey().Bytes()),
		Auth:      base64.RawURLEncoding.EncodeToString(auth),
		CreatedAt: time.Time{},
	}
	require.NoError(t, sender.Send(t.Context(), sub, note("hi", "there")))

	status = http.StatusGone
	assert.ErrorIs(t, sender.Send(t.Context(), sub, note("hi", "there")), push.ErrGone)
	status = http.StatusInternalServerError
	require.Error(t, sender.Send(t.Context(), sub, note("hi", "there")))

	// A malformed key never reaches the push service.
	bad := sub
	bad.P256dh = "not-a-key"
	require.Error(t, sender.Send(t.Context(), bad, note("hi", "there")))
}

func TestServiceContextRoundTrip(t *testing.T) {
	t.Parallel()
	assert.Nil(t, push.FromContext(t.Context()))
	svc := push.NewService(newFakeStore(), nil, "pub", logging.NewNopLogger())
	ctx := push.WithService(t.Context(), svc)
	assert.Same(t, svc, push.FromContext(ctx))
}
