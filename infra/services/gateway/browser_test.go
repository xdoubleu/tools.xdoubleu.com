package gateway_test

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// browser follows links and keeps cookies as a real one does.
type browser struct {
	client *http.Client
	jar    http.CookieJar
	header http.Header
	// send says where a host is really found.
	send     map[string]string
	certPool *x509.CertPool
}

type page struct {
	status              int
	url, location, body string
}

func (s *stack) visitor(t *testing.T, header http.Header) *browser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	b := &browser{
		client: nil, jar: jar, header: header, certPool: s.certPool,
		send: map[string]string{
			pocketIDHost: s.pocketID, gatewayHost: s.gateway,
			"trains.xdoubleu.com:443": s.gateway, "todos.xdoubleu.com:443": s.gateway,
			"family.xdoubleu.com:443": s.gateway, "connections.xdoubleu.com:443": s.gateway,
			"games.xdoubleu.com:443": s.gateway, "movies.xdoubleu.com:443": s.gateway,
			"books.xdoubleu.com:443": s.gateway, "food.xdoubleu.com:443": s.gateway,
			"feeds.xdoubleu.com:443": s.gateway, "alerts.xdoubleu.com:443": s.gateway,
			"learningpaths.xdoubleu.com:443": s.gateway, "taste.xdoubleu.com:443": s.gateway,
			"id.xdoubleu.com:443": s.gateway, "ai.xdoubleu.com:443": s.gateway,
			"tools.xdoubleu.com:443": s.gateway, "mcp.xdoubleu.com:443": s.gateway,
		},
	}

	b.client = &http.Client{Jar: jar, Transport: b, Timeout: startTimeout}
	return b
}

// RoundTrip finds the containers, and allows secure cookies without https.
func (b *browser) RoundTrip(r *http.Request) (*http.Response, error) {
	//nolint:exhaustruct // the defaults are fine
	transport := &http.Transport{
		DisableKeepAlives: true,
		TLSClientConfig:   &tls.Config{RootCAs: b.certPool},
		DialContext: func(ctx context.Context, _, host string) (net.Conn, error) {
			//nolint:exhaustruct // the defaults are fine
			return (&net.Dialer{}).DialContext(ctx, "tcp", b.send[host])
		},
	}
	res, err := transport.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	for i, cookie := range res.Header["Set-Cookie"] {
		res.Header["Set-Cookie"][i] = strings.ReplaceAll(cookie, "; Secure", "")
	}
	return res, nil
}

func (b *browser) do(t *testing.T, method, address string, form url.Values) page {
	t.Helper()
	req, err := http.NewRequestWithContext(
		t.Context(), method, address, strings.NewReader(form.Encode()))
	require.NoError(t, err)
	for name, values := range b.header {
		req.Header[name] = values
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", pollsURL)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	res, err := b.client.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return page{
		status: res.StatusCode, url: res.Request.URL.String(),
		location: res.Header.Get("Location"), body: string(body),
	}
}

// notFollowing keeps the cookies and stops at the first answer.
func (b *browser) notFollowing() *browser {
	copied := *b
	client := *b.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	copied.client = &client
	return &copied
}

// inside says whether Polls showed the page.
func (p page) inside() bool {
	return p.status == http.StatusOK && strings.HasPrefix(p.url, pollsURL)
}

// asksToSignIn says whether Pocket ID wants to know who this is.
func (p page) asksToSignIn() bool {
	return strings.HasPrefix(p.url, pocketIDURL+"/interaction")
}

func (b *browser) get(t *testing.T, address string) page {
	t.Helper()
	return b.do(t, http.MethodGet, address, nil)
}

// asksEverywhere checks that only voting is public, and nothing that looks like it.
func (b *browser) asksEverywhere(t *testing.T) {
	t.Helper()
	for _, path := range []string{
		"/new", "/polls", "/polls/new", "/voted", "/vote/../new",
	} {
		assert.True(t, b.get(t, pollsURL+path).asksToSignIn(), path)
	}
}

func (b *browser) post(t *testing.T, address string, form url.Values) page {
	t.Helper()
	return b.do(t, http.MethodPost, address, form)
}

// signIn signs in to Pocket ID with a code for one time, instead of a passkey.
func (s *stack) signIn(t *testing.T, b *browser, person string) {
	t.Helper()
	code := s.admin(t, http.MethodPost, "users/"+person+"/one-time-access-token",
		object{"userId": person, "ttl": "1h"})["token"]
	s.ask(t, b.client, http.MethodPost, "one-time-access-token", object{"token": code})
}

// signedIn is a browser that has been signed in to Pocket ID and opened Polls.
func (s *stack) signedIn(t *testing.T, person string) *browser {
	t.Helper()
	b := s.visitor(t, nil)
	s.signIn(t, b, person)
	b.get(t, list)
	return b
}

var (
	pollPage  = regexp.MustCompile(`/[0-9a-f-]{36}$`)
	shareLink = regexp.MustCompile(`/vote/[A-Za-z0-9_-]+`)
)

// create sends the form for a new poll and returns the poll's address.
func (b *browser) create(t *testing.T) string {
	t.Helper()
	got := b.post(t, pollsURL+"/new", url.Values{
		"title": {"Dinner"}, "date": {"2099-01-01T19:00"}, "intent": {"create"},
	})
	require.Equal(t, http.StatusOK, got.status, got.url)
	require.Regexp(t, pollPage, got.url)
	return got.url
}

func (b *browser) shareLink(t *testing.T, poll string) string {
	t.Helper()
	link := shareLink.FindString(b.get(t, poll).body)
	require.NotEmpty(t, link)
	return pollsURL + link
}

// leavePocketID forgets the sign-in there, and keeps the one for Polls.
func (b *browser) leavePocketID(t *testing.T) {
	t.Helper()
	at, err := url.Parse(pollsURL)
	require.NoError(t, err)
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	jar.SetCookies(at, b.jar.Cookies(at))
	b.jar, b.client.Jar = jar, jar
}

// expire does what an hour does: the gateway's session is over, and only what it
// keeps to renew it still works.
func (b *browser) expire(t *testing.T, key string) {
	t.Helper()
	raw, err := hex.DecodeString(key)
	require.NoError(t, err)
	block, err := aes.NewCipher(raw)
	require.NoError(t, err)
	seal, err := cipher.NewGCM(block)
	require.NoError(t, err)
	unpack, err := zstd.NewReader(nil)
	require.NoError(t, err)
	defer unpack.Close()

	at, err := url.Parse(pollsURL)
	require.NoError(t, err)
	expired := 0
	for _, cookie := range b.jar.Cookies(at) {
		if !strings.HasPrefix(cookie.Name, "agw_oidc_s_") {
			continue
		}
		sealed, decodeErr := base64.StdEncoding.DecodeString(cookie.Value)
		require.NoError(t, decodeErr)
		nonce := sealed[:seal.NonceSize()]
		plain, openErr := seal.Open(nil, nonce, sealed[seal.NonceSize():], nil)
		require.NoError(t, openErr)
		// The gateway packs it, but also takes one that isn't.
		require.Equal(t, byte(1), plain[0])
		plain, openErr = unpack.DecodeAll(plain[1:], nil)
		require.NoError(t, openErr)
		session := object{}
		require.NoError(t, json.Unmarshal(plain, &session))
		require.Contains(t, session, "expiresAtUnix")
		session["expiresAtUnix"] = time.Now().Add(-time.Minute).Unix()
		plain, err = json.Marshal(session)
		require.NoError(t, err)
		// The same nonce again is fine for a throwaway key.
		cookie.Value = base64.StdEncoding.EncodeToString(
			seal.Seal(nonce[:len(nonce):len(nonce)], nonce, plain, nil))
		cookie.Path = "/"
		b.jar.SetCookies(at, []*http.Cookie{cookie})
		expired++
	}
	require.Equal(t, 1, expired)
}
