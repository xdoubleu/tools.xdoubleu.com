package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	authv1 "tools.xdoubleu.com/gen/auth/v1"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/identity/pocketid"
	pocketidadapters "tools.xdoubleu.com/platform/api/identity/pocketid/adapters"
	"tools.xdoubleu.com/platform/api/testhelper"
)

const pocketIDTestClient = "tools"

// fakePocketID signs ID tokens for whatever claims a test sets.
type fakePocketID struct {
	*httptest.Server
	key *rsa.PrivateKey
	// signer differs from key to forge a token.
	signer    *rsa.PrivateKey
	claims    jwt.MapClaims
	challenge string
	// userInfo is what Pocket ID says about the person now; nil refuses them.
	userInfo map[string]any
	// expiresIn is how long an access token works, in seconds.
	expiresIn int
	// refresh is the one refresh token that works; every use replaces it.
	refresh string
	// programs are the programs' tokens that still count.
	programs map[string]bool
}

func newFakePocketID(t *testing.T) *fakePocketID {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	f := &fakePocketID{
		Server: nil, key: key, signer: key, claims: jwt.MapClaims{}, challenge: "",
		userInfo: map[string]any{}, expiresIn: 3600, refresh: "",
		programs: map[string]bool{},
	}
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, body any) {
		w.Header().Set("Content-Type", "application/json")
		assert.NoError(t, json.NewEncoder(w).Encode(body))
	}
	mux.HandleFunc("/.well-known/openid-configuration",
		func(w http.ResponseWriter, _ *http.Request) {
			reply(w, map[string]any{
				"issuer": f.URL, "authorization_endpoint": f.URL + "/authorize",
				"token_endpoint": f.URL + "/token", "jwks_uri": f.URL + "/jwks",
				"userinfo_endpoint":                     f.URL + "/userinfo",
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		e := big.NewInt(int64(f.key.E)).Bytes()
		reply(w, map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k",
			"n": base64.RawURLEncoding.EncodeToString(f.key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(e),
		}}})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if f.userInfo == nil || (token != "a"+f.refresh && !f.programs[token]) {
			http.Error(w, `{"error":"request_unauthorized"}`, http.StatusUnauthorized)
			return
		}
		reply(w, f.userInfo)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		renewing := r.FormValue("grant_type") == "refresh_token"
		if renewing && f.userInfo != nil && r.FormValue("refresh_token") == f.refresh {
			f.refresh = uuid.NewString()
			reply(w, map[string]any{
				"access_token": "a" + f.refresh, "token_type": "Bearer",
				"refresh_token": f.refresh, "expires_in": f.expiresIn,
			})
			return
		}
		if r.FormValue("code") != "good" ||
			oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")) != f.challenge {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			assert.NoError(t, json.NewEncoder(w).Encode(
				map[string]string{"error": "invalid_grant"}))
			return
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, f.claims)
		tok.Header["kid"] = "k"
		signed, signErr := tok.SignedString(f.signer)
		assert.NoError(t, signErr)
		f.refresh = uuid.NewString()
		reply(w, map[string]any{
			"access_token": "a" + f.refresh, "token_type": "Bearer", "id_token": signed,
			"refresh_token": f.refresh, "expires_in": f.expiresIn,
		})
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

// usePocketID points the app at a fake Pocket ID for one test.
func usePocketID(t *testing.T) *fakePocketID {
	t.Helper()
	f := newFakePocketID(t)
	before := testApp.config
	testApp.config.PocketIDIssuer = f.URL
	testApp.config.PocketIDClientID = pocketIDTestClient
	testApp.pocketID = testApp.pocketIDFlow()
	t.Cleanup(func() {
		testApp.config = before
		testApp.pocketID = nil
		testApp.auth.People = nil
	})
	return f
}

// answer prepares the token for the trip that starts at location and returns
// the callback URL Pocket ID would send the browser to.
func (f *fakePocketID) answer(t *testing.T, location, subject string) string {
	t.Helper()
	u, err := url.Parse(location)
	require.NoError(t, err)
	q := u.Query()
	require.Equal(t, pocketIDTestClient, q.Get("client_id"))
	require.Equal(t, "S256", q.Get("code_challenge_method"))
	f.challenge = q.Get("code_challenge")
	f.claims = jwt.MapClaims{
		"iss": f.URL, "aud": pocketIDTestClient, "sub": subject,
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
		"nonce": q.Get("nonce"), "preferred_username": "someone",
	}
	f.userInfo = map[string]any{"sub": subject}
	return pocketid.CallbackPath + "?code=good&state=" + url.QueryEscape(q.Get("state"))
}

func startPocketID(t *testing.T, next string) (string, []*http.Cookie) {
	t.Helper()
	rr := doInProcess(t, http.MethodGet,
		pocketid.StartPath+"?next="+url.QueryEscape(next), "", "")
	require.Equal(t, http.StatusFound, rr.Code)
	return rr.Header().Get("Location"), rr.Result().Cookies()
}

func finishPocketID(
	t *testing.T, callback string, cookies ...*http.Cookie,
) (string, map[string]string) {
	t.Helper()
	rr := doInProcess(t, http.MethodGet, callback, "", "", cookies...)
	require.Equal(t, http.StatusFound, rr.Code)
	set := map[string]string{}
	for _, c := range rr.Result().Cookies() {
		set[c.Name] = c.Value
	}
	location, ok := cutWebURL(rr.Header().Get("Location"))
	require.True(t, ok)
	return location, set
}

func cutWebURL(location string) (string, bool) {
	web := testApp.config.WebURL
	if len(location) < len(web) || location[:len(web)] != web {
		return location, false
	}
	return location[len(web):], true
}

func linkPocketID(t *testing.T, userID, subject string) {
	t.Helper()
	require.NoError(t, pocketidadapters.NewLinks(testApp.db).Link(
		context.Background(), userID,
		pocketid.Identity{
			Subject: subject, Username: "someone", Groups: nil,
			SignedInAt: time.Now(),
			Grant: pocketid.Grant{
				AccessToken: "", RefreshToken: "", Expiry: time.Time{},
			},
		},
	))
}

func TestPocketID_SignsInALinkedAccount(t *testing.T) {
	f := usePocketID(t)
	userID := subjectOf(t, freshTestUser(t))
	subject := uuid.NewString()
	linkPocketID(t, userID, subject)

	location, cookies := startPocketID(t, "/food?week=1")
	page, set := finishPocketID(t, f.answer(t, location, subject), cookies...)

	assert.Equal(t, "/food?week=1", page)
	assert.Equal(t, userID, subjectOf(t, set["accessToken"]))
	_, _, _, err := testApp.auth.RefreshSession(context.Background(), set["refreshToken"])
	assert.NoError(t, err)
}

// signInWithGroups signs a linked user in through Pocket ID with these groups.
func signInWithGroups(
	t *testing.T, f *fakePocketID, subject string, groups []string,
) string {
	t.Helper()
	location, cookies := startPocketID(t, "/")
	require.Contains(t, location, "groups")
	callback := f.answer(t, location, subject)
	if groups != nil {
		f.claims["groups"] = groups
		f.userInfo["groups"] = groups
	}
	page, set := finishPocketID(t, callback, cookies...)
	require.Equal(t, "/", page)
	require.Contains(t, set, "accessToken")
	return set["accessToken"]
}

func TestPocketID_GroupsDecideAccess(t *testing.T) {
	tests := map[string]struct {
		role   domain.Role
		groups []string
		want   []string
		admin  bool
	}{
		"apps are added and removed": {
			domain.RoleUser, []string{"food", "movies"}, []string{"food", "movies"}, false,
		},
		"no groups means no apps": {domain.RoleUser, nil, []string{}, false},
		"another service's group gives nothing": {
			domain.RoleUser, []string{"cloudflare_one"}, []string{}, false,
		},
		"a group for managing an app is a grant of its own": {
			domain.RoleUser,
			[]string{"factory", "factory_admin", "books_admin"},
			[]string{"factory", "factory_admin", "books_admin"},
			false,
		},
		"the admin group makes an admin, with no app": {
			domain.RoleUser, []string{pocketid.AdminGroup}, []string{}, true,
		},
		"an admin outside the group loses it": {
			domain.RoleAdmin, []string{"food"}, []string{"food"}, false,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := usePocketID(t)
			ctx := context.Background()
			repo := testApp.appUsersRepo
			userID := subjectOf(t, freshTestUser(t))
			require.NoError(t, repo.Upsert(ctx, userID, userID+"@example.com"))
			require.NoError(t, repo.SetRole(ctx, userID, tt.role))
			for _, app := range []string{"food", "books", "gone"} {
				require.NoError(t, repo.SetAppAccess(ctx, userID, app, true))
			}
			subject := uuid.NewString()
			linkPocketID(t, userID, subject)

			signInWithGroups(t, f, subject, tt.groups)

			user, err := repo.GetByID(ctx, userID)
			require.NoError(t, err)
			// "gone" is not one of the apps, so it is left alone.
			assert.ElementsMatch(t, append([]string{"gone"}, tt.want...), user.AppAccess)
			assert.ElementsMatch(t, user.AppAccess, user.WriteAccess)
			assert.Equal(t, tt.admin, user.Role == domain.RoleAdmin)
		})
	}
}

// newRequest forgets what the app asked Pocket ID a moment ago.
func newRequest(t *testing.T, token string) (*domain.User, error) {
	t.Helper()
	testApp.pocketID = testApp.pocketIDFlow()
	return testApp.auth.ResolveToken(context.Background(), token)
}

func TestPocketID_OnlyANewPasskeyCheckIsRecent(t *testing.T) {
	f := usePocketID(t)
	subject := uuid.NewString()
	linkPocketID(t, subjectOf(t, freshTestUser(t)), subject)
	ctx := context.Background()

	for name, tc := range map[string]struct {
		query  string
		prompt string
		at     time.Time
		err    error
	}{
		"through an open Pocket ID session": {
			"", "", time.Now().Add(-time.Hour), auth.ErrRecentSignInRequired,
		},
		"asked again": {"&confirm=1", "login", time.Now(), nil},
	} {
		t.Run(name, func(t *testing.T) {
			rr := doInProcess(t, http.MethodGet,
				pocketid.StartPath+"?next=%2Ffactory"+tc.query, "", "")
			location := rr.Header().Get("Location")
			assert.Equal(t, tc.prompt, queryOf(t, location).Get("prompt"))

			callback := f.answer(t, location, subject)
			f.claims["auth_time"] = tc.at.Unix()
			page, set := finishPocketID(t, callback, rr.Result().Cookies()...)
			assert.Equal(t, "/factory", page)
			session := set["accessToken"]
			require.ErrorIs(t, testApp.auth.RequireRecentSignIn(ctx, session), tc.err)

			// Renewing the session doesn't make the sign-in recent.
			_, access, _, err := testApp.auth.RefreshSession(ctx, set["refreshToken"])
			require.NoError(t, err)
			require.ErrorIs(t,
				testApp.auth.RequireRecentSignIn(ctx, access.Value), tc.err)
		})
	}
}

func queryOf(t *testing.T, location string) url.Values {
	t.Helper()
	u, err := url.Parse(location)
	require.NoError(t, err)
	return u.Query()
}

func TestPocketID_ARemovedGroupCountsWithoutANewSignIn(t *testing.T) {
	for name, expiresIn := range map[string]int{
		"with the same token": 3600, "with a renewed token": 1,
	} {
		t.Run(name, func(t *testing.T) {
			f := usePocketID(t)
			f.expiresIn = expiresIn
			subject := uuid.NewString()
			linkPocketID(t, subjectOf(t, freshTestUser(t)), subject)
			session := signInWithGroups(t, f, subject, []string{"food", "movies"})

			user, err := newRequest(t, session)
			require.NoError(t, err)
			assert.ElementsMatch(t, []string{"food", "movies"}, user.AppAccess)

			f.userInfo["groups"] = []string{"movies"}
			user, err = newRequest(t, session)
			require.NoError(t, err)
			assert.Equal(t, []string{"movies"}, user.AppAccess)
		})
	}
}

func TestPocketID_ADisabledAccountIsOutAtOnce(t *testing.T) {
	f := usePocketID(t)
	userID := subjectOf(t, freshTestUser(t))
	subject := uuid.NewString()
	linkPocketID(t, userID, subject)
	session := signInWithGroups(t, f, subject, []string{"food", pocketid.AdminGroup})

	f.userInfo = nil
	_, err := newRequest(t, session)
	require.ErrorIs(t, err, pocketid.ErrRefused)

	// Whatever way they still get in, nothing is left to open.
	user, err := testApp.appUsersRepo.GetByID(context.Background(), userID)
	require.NoError(t, err)
	assert.Empty(t, user.AppAccess)
	assert.Equal(t, domain.RoleUser, user.Role)
}

func TestPocketID_BeingDownDoesNotLockPeopleOut(t *testing.T) {
	f := usePocketID(t)
	subject := uuid.NewString()
	linkPocketID(t, subjectOf(t, freshTestUser(t)), subject)
	session := signInWithGroups(t, f, subject, []string{"food"})
	_, err := newRequest(t, session)
	require.NoError(t, err)

	f.Close()
	user, err := newRequest(t, session)
	require.NoError(t, err)
	assert.Equal(t, []string{"food"}, user.AppAccess)
}

func TestPocketID_StoresGrantsEncrypted(t *testing.T) {
	f := usePocketID(t)
	userID := subjectOf(t, freshTestUser(t))
	subject := uuid.NewString()
	linkPocketID(t, userID, subject)
	signInWithGroups(t, f, subject, []string{"food"})

	var sealed []byte
	require.NoError(t, testApp.db.QueryRow(context.Background(),
		`SELECT sealed_grant FROM auth.pocket_id_links WHERE user_id = $1`, userID,
	).Scan(&sealed))
	assert.NotEmpty(t, sealed)
	assert.NotContains(t, string(sealed), f.refresh)

	unreadable := pocketidadapters.NewGrants(testApp.db, nil)
	_, err := unreadable.GrantOf(context.Background(), userID)
	require.Error(t, err)
	require.NotErrorIs(t, err, pocketid.ErrNoGrant)
}

func TestPocketID_GroupsNeverChangeAnAgent(t *testing.T) {
	ctx := context.Background()
	repo := testApp.appUsersRepo
	userID := subjectOf(t, freshTestUser(t))
	require.NoError(t, repo.Upsert(ctx, userID, userID+"@example.com"))
	require.NoError(t, repo.SetRole(ctx, userID, domain.RoleAgent))

	require.NoError(t, repo.SetPersonAccess(
		ctx, userID, true, []string{"food"}, []string{"food"},
	))

	user, err := repo.GetByID(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, domain.RoleAgent, user.Role)
	assert.Empty(t, user.AppAccess)
}

func TestPocketID_RefusesAnythingElse(t *testing.T) {
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	tests := map[string]struct {
		change func(f *fakePocketID)
		page   string
	}{
		"unknown account": {
			func(f *fakePocketID) { f.claims["sub"] = uuid.NewString() },
			"/auth/sign-in?pocket_id=unknown",
		},
		"expired token": {
			func(f *fakePocketID) { f.claims["exp"] = time.Now().Add(-time.Hour).Unix() },
			"/auth/sign-in?pocket_id=failed",
		},
		"forged signature": {
			func(f *fakePocketID) { f.signer = other },
			"/auth/sign-in?pocket_id=failed",
		},
		"another app's token": {
			func(f *fakePocketID) { f.claims["aud"] = "open-webui" },
			"/auth/sign-in?pocket_id=failed",
		},
		"another issuer": {
			func(f *fakePocketID) { f.claims["iss"] = "https://evil.example" },
			"/auth/sign-in?pocket_id=failed",
		},
		"another trip's token": {
			func(f *fakePocketID) { f.claims["nonce"] = "other" },
			"/auth/sign-in?pocket_id=failed",
		},
		"another trip's code": {
			func(f *fakePocketID) { f.challenge = "other" },
			"/auth/sign-in?pocket_id=failed",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := usePocketID(t)
			subject := uuid.NewString()
			linkPocketID(t, subjectOf(t, freshTestUser(t)), subject)
			location, cookies := startPocketID(t, "/")
			callback := f.answer(t, location, subject)
			tt.change(f)

			page, set := finishPocketID(t, callback, cookies...)

			assert.Equal(t, tt.page, page)
			assert.NotContains(t, set, "accessToken")
			assert.NotContains(t, set, "refreshToken")
		})
	}
}

func TestPocketID_CallbackNeedsTheBrowserThatStarted(t *testing.T) {
	f := usePocketID(t)
	subject := uuid.NewString()
	linkPocketID(t, subjectOf(t, freshTestUser(t)), subject)
	location, _ := startPocketID(t, "/")
	callback := f.answer(t, location, subject)
	_, otherBrowser := startPocketID(t, "/")

	page, set := finishPocketID(t, callback)
	assert.Equal(t, "/auth/sign-in?pocket_id=failed", page)
	assert.NotContains(t, set, "accessToken")

	page, set = finishPocketID(t, callback, otherBrowser...)
	assert.Equal(t, "/auth/sign-in?pocket_id=failed", page)
	assert.NotContains(t, set, "accessToken")
}

func TestPocketID_RefusesADeactivatedAccount(t *testing.T) {
	f := usePocketID(t)
	userID := subjectOf(t, freshTestUser(t))
	subject := uuid.NewString()
	linkPocketID(t, userID, subject)
	require.NoError(t, testApp.auth.DeactivateUser(context.Background(), userID))

	location, cookies := startPocketID(t, "/")
	page, set := finishPocketID(t, f.answer(t, location, subject), cookies...)

	assert.Equal(t, "/auth/sign-in?pocket_id=failed", page)
	assert.NotContains(t, set, "accessToken")
}

func TestPocketID_NextStaysOnThisSite(t *testing.T) {
	f := usePocketID(t)
	subject := uuid.NewString()
	linkPocketID(t, subjectOf(t, freshTestUser(t)), subject)
	for _, next := range []string{
		"https://evil.example", "//evil.example", `/\evil.example`, "food", "",
		"/\t/evil.example", "javascript:alert(1)",
	} {
		location, cookies := startPocketID(t, next)
		page, _ := finishPocketID(t, f.answer(t, location, subject), cookies...)
		assert.Equal(t, "/", page, next)
	}
}

func TestPocketID_LinksAndUnlinks(t *testing.T) {
	f := usePocketID(t)
	client := mfaClient(t)
	session := http.Cookie{Name: "accessToken", Value: freshTestUser(t)}
	subject := uuid.NewString()

	attempt, location := beginPocketIDLink(t, client.BeginPocketIDLink, session)
	page, _ := finishPocketID(t, f.answer(t, location, subject), &session, attempt)
	assert.Equal(t, "/settings?pocket_id=linked", page)

	ctx := withCookies(context.Background(), session)
	got, err := client.GetPocketIDLink(ctx, &authv1.GetPocketIDLinkRequest{})
	require.NoError(t, err)
	assert.True(t, got.Linked)
	assert.Equal(t, "someone", got.Username)

	// Someone else can't link the same Pocket ID account.
	second := http.Cookie{Name: "accessToken", Value: freshTestUser(t)}
	attempt, location = beginPocketIDLink(t, client.BeginPocketIDLink, second)
	page, _ = finishPocketID(t, f.answer(t, location, subject), &second, attempt)
	assert.Equal(t, "/settings?pocket_id=taken", page)

	_, err = client.UnlinkPocketID(
		withCookies(context.Background(), session), &authv1.UnlinkPocketIDRequest{})
	require.NoError(t, err)
	got, err = client.GetPocketIDLink(
		withCookies(context.Background(), session), &authv1.GetPocketIDLinkRequest{})
	require.NoError(t, err)
	assert.False(t, got.Linked)
}

func TestPocketID_LinkNeedsTheSamePersonSignedIn(t *testing.T) {
	f := usePocketID(t)
	client := mfaClient(t)
	session := http.Cookie{Name: "accessToken", Value: freshTestUser(t)}
	other := http.Cookie{Name: "accessToken", Value: freshTestUser(t)}
	attempt, location := beginPocketIDLink(t, client.BeginPocketIDLink, session)
	callback := f.answer(t, location, uuid.NewString())

	page, _ := finishPocketID(t, callback, attempt)
	assert.Equal(t, "/settings?pocket_id=failed", page)
	page, _ = finishPocketID(t, callback, &other, attempt)
	assert.Equal(t, "/settings?pocket_id=failed", page)
}

func TestPocketID_LinkingNeedsARecentSignIn(t *testing.T) {
	usePocketID(t)
	client := mfaClient(t)
	userID := subjectOf(t, freshTestUser(t))
	old := http.Cookie{Name: "accessToken", Value: signedAccessToken(t, userID, time.Hour)}

	_, err := client.BeginPocketIDLink(
		withCookies(context.Background(), old), &authv1.BeginPocketIDLinkRequest{})
	requireCode(t, err, connect.CodeFailedPrecondition)
	_, err = client.UnlinkPocketID(
		withCookies(context.Background(), old), &authv1.UnlinkPocketIDRequest{})
	requireCode(t, err, connect.CodeFailedPrecondition)
	_, err = client.BeginPocketIDLink(
		context.Background(), &authv1.BeginPocketIDLinkRequest{})
	requireCode(t, err, connect.CodeUnauthenticated)
}

func TestPocketID_Unreachable(t *testing.T) {
	f := usePocketID(t)
	f.Close()

	location, _ := startPocketID(t, "/")
	assert.Equal(t, testApp.config.WebURL+"/auth/sign-in?pocket_id=failed", location)

	session := http.Cookie{Name: "accessToken", Value: freshTestUser(t)}
	_, err := mfaClient(t).BeginPocketIDLink(
		withCookies(context.Background(), session), &authv1.BeginPocketIDLinkRequest{})
	requireCode(t, err, connect.CodeUnavailable)
}

func TestPocketID_OffWithoutAnIssuer(t *testing.T) {
	rr := doInProcess(t, http.MethodGet, pocketid.StartPath, "", "")
	assert.Equal(t, http.StatusNotFound, rr.Code)

	session := http.Cookie{Name: "accessToken", Value: freshTestUser(t)}
	_, err := mfaClient(t).GetPocketIDLink(
		withCookies(context.Background(), session), &authv1.GetPocketIDLinkRequest{})
	requireCode(t, err, connect.CodeUnavailable)
}

// beginPocketIDLink returns the attempt cookie and where the browser goes.
func beginPocketIDLink(
	t *testing.T,
	begin func(
		context.Context, *authv1.BeginPocketIDLinkRequest,
	) (*authv1.BeginPocketIDLinkResponse, error),
	session http.Cookie,
) (*http.Cookie, string) {
	t.Helper()
	ctx, info := connect.NewClientContext(context.Background())
	info.RequestHeader().Set("Cookie", session.Name+"="+session.Value)
	res, err := begin(ctx, &authv1.BeginPocketIDLinkRequest{})
	require.NoError(t, err)
	cookie, err := http.ParseSetCookie(info.ResponseHeader().Get("Set-Cookie"))
	require.NoError(t, err)
	return cookie, res.Url
}

func TestPocketID_GrantStore(t *testing.T) {
	ctx := t.Context()
	usePocketID(t)
	userID := subjectOf(t, freshTestUser(t))
	grants := pocketidadapters.NewGrants(testApp.db, testApp.authSealer)
	grant := pocketid.Grant{
		AccessToken: "a1", RefreshToken: "r1", Expiry: time.Now().UTC(),
	}
	at := time.Now().UTC().Truncate(time.Second)

	require.ErrorIs(t, grants.SaveGrant(ctx, userID, grant, at), pocketid.ErrNotLinked)
	linkPocketID(t, userID, uuid.NewString())
	require.NoError(t, grants.SaveGrant(ctx, userID, grant, at))
	old, err := grants.GrantOf(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, grant, old.Grant)

	later := at.Add(time.Minute)
	require.NoError(t, grants.ConfirmGrant(ctx, userID, later))
	confirmed, err := grants.GrantOf(ctx, userID)
	require.NoError(t, err)
	assert.True(t, confirmed.ConfirmedAt.Equal(later))

	// A sign-in in the meantime wins over forgetting what came before it.
	require.NoError(t, grants.SaveGrant(ctx, userID, grant, later))
	require.NoError(t, grants.ForgetGrant(ctx, userID, old))
	newer, err := grants.GrantOf(ctx, userID)
	require.NoError(t, err)
	require.NoError(t, grants.ForgetGrant(ctx, userID, newer))
	_, err = grants.GrantOf(ctx, userID)
	require.ErrorIs(t, err, pocketid.ErrNoGrant)
}

func TestPocketID_GrantStoreFailsClosed(t *testing.T) {
	ctx := t.Context()
	grant := pocketid.Grant{AccessToken: "a1", RefreshToken: "r1", Expiry: time.Time{}}
	keyless := pocketidadapters.NewGrants(testApp.db, nil)
	require.Error(t, keyless.SaveGrant(ctx, "someone", grant, time.Now()))

	down := testhelper.FailingDB{
		DB:   nil,
		Fuse: &testhelper.Fuse{Left: 0, Err: assert.AnError, Blown: false},
	}
	broken := pocketidadapters.NewGrants(down, testApp.authSealer)
	_, err := broken.GrantOf(ctx, "someone")
	require.ErrorIs(t, err, assert.AnError)
	require.ErrorIs(t, broken.SaveGrant(ctx, "someone", grant, time.Now()), assert.AnError)
}
