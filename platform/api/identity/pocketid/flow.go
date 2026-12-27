package pocketid

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	attemptTTL = 10 * time.Minute

	// StartPath and CallbackPath are the browser's two stops here.
	StartPath    = "/auth/pocket-id/start"
	CallbackPath = "/auth/pocket-id/callback"

	signInPage   = "/auth/sign-in"
	settingsPage = "/settings"

	resultLinked   = "linked"
	resultTaken    = "taken"
	resultUnknown  = "unknown"
	resultFailed   = "failed"
	resultParam    = "pocket_id"
	confirmParam   = "confirm"
	accessTokenKey = "accessToken"
)

// IdentityProvider is Pocket ID.
type IdentityProvider interface {
	AuthURL(ctx context.Context, a Attempt) (string, error)
	Identify(ctx context.Context, a Attempt, code string) (Identity, error)
}

// Links knows which Pocket ID account belongs to which user.
type Links interface {
	UserFor(ctx context.Context, subject string) (string, error)
	Link(ctx context.Context, userID string, who Identity) error
}

// Sessions opens and reads the app's own sessions.
type Sessions interface {
	// OpenSession opens a session for someone who signed in at signedInAt.
	OpenSession(
		ctx context.Context, userID string, signedInAt time.Time,
	) ([]*http.Cookie, error)
	SessionUserID(ctx context.Context, accessToken string) (string, error)
}

// Flow takes a browser to Pocket ID and back.
type Flow struct {
	provider IdentityProvider
	links    Links
	sessions Sessions
	watch    *Watch
	webURL   string
	secure   bool
	logger   *slog.Logger
}

// NewFlow sends browsers back to webURL; secure cookies need HTTPS.
func NewFlow(
	provider IdentityProvider,
	links Links,
	sessions Sessions,
	watch *Watch,
	webURL string,
	secure bool,
	logger *slog.Logger,
) *Flow {
	return &Flow{
		provider: provider, links: links, sessions: sessions,
		watch: watch, webURL: webURL, secure: secure, logger: logger,
	}
}

// Start sends the browser to Pocket ID to sign in, or with confirm=1 to prove
// again who they are.
func (f *Flow) Start(w http.ResponseWriter, r *http.Request) {
	next := localPath(r.URL.Query().Get("next"))
	attempt := NewSignIn(next)
	if r.URL.Query().Get(confirmParam) == "1" {
		attempt = NewConfirmation(next)
	}
	location, cookie, err := f.begin(r.Context(), attempt)
	if err != nil {
		f.logger.ErrorContext(r.Context(), "pocket id start failed",
			slog.Any("error", err))
		f.finish(w, r, signInPage, resultFailed)
		return
	}
	http.SetCookie(w, cookie)
	//nolint:gosec // location is the configured Pocket ID, next only sits in the cookie
	http.Redirect(w, r, location, http.StatusFound)
}

// BeginLink returns where the browser goes to link an account to userID, and
// the cookie it needs to come back with.
func (f *Flow) BeginLink(
	ctx context.Context,
	userID string,
) (string, *http.Cookie, error) {
	return f.begin(ctx, NewLink(userID))
}

func (f *Flow) begin(
	ctx context.Context,
	a Attempt,
) (string, *http.Cookie, error) {
	value, err := a.encode()
	if err != nil {
		return "", nil, err
	}
	location, err := f.provider.AuthURL(ctx, a)
	if err != nil {
		return "", nil, err
	}
	return location, f.cookie(value, int(attemptTTL.Seconds())), nil
}

// Callback is where Pocket ID sends the browser back to.
func (f *Flow) Callback(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, f.cookie("", -1))
	a, ok := f.attemptOf(r)
	if !ok {
		f.finish(w, r, signInPage, resultFailed)
		return
	}
	page := signInPage
	if a.LinkUserID != "" {
		page = settingsPage
	}
	who, err := f.provider.Identify(r.Context(), a, r.URL.Query().Get("code"))
	if err != nil {
		f.logger.WarnContext(r.Context(), "pocket id sign-in refused",
			slog.Any("error", err))
		f.finish(w, r, page, resultFailed)
		return
	}
	if a.LinkUserID != "" {
		f.finish(w, r, page, f.link(r, a.LinkUserID, who))
		return
	}
	f.signIn(w, r, a.Next, who)
}

// link needs the person who started linking to still be the one signed in.
func (f *Flow) link(r *http.Request, userID string, who Identity) string {
	cookie, err := r.Cookie(accessTokenKey)
	if err != nil {
		return resultFailed
	}
	current, err := f.sessions.SessionUserID(r.Context(), cookie.Value)
	if err != nil || current != userID {
		return resultFailed
	}
	err = f.links.Link(r.Context(), userID, who)
	switch {
	case errors.Is(err, ErrAlreadyLinked):
		return resultTaken
	case err != nil:
		f.logger.ErrorContext(r.Context(), "pocket id link failed",
			slog.Any("error", err))
		return resultFailed
	}
	return resultLinked
}

func (f *Flow) signIn(
	w http.ResponseWriter,
	r *http.Request,
	next string,
	who Identity,
) {
	userID, err := f.links.UserFor(r.Context(), who.Subject)
	if errors.Is(err, ErrNotLinked) {
		f.finish(w, r, signInPage, resultUnknown)
		return
	}
	var cookies []*http.Cookie
	if err == nil {
		// Before the session, so nobody gets in with the access they had before.
		err = f.watch.SignedIn(r.Context(), userID, who)
	}
	if err == nil {
		cookies, err = f.sessions.OpenSession(r.Context(), userID, who.SignedInAt)
	}
	if err != nil {
		f.logger.WarnContext(r.Context(), "pocket id session refused",
			slog.Any("error", err))
		f.finish(w, r, signInPage, resultFailed)
		return
	}
	for _, c := range cookies {
		http.SetCookie(w, c)
	}
	http.Redirect(w, r, f.webURL+localPath(next), http.StatusFound)
}

// attemptOf returns the browser's attempt when the state in the URL is its own.
func (f *Flow) attemptOf(r *http.Request) (Attempt, bool) {
	var none Attempt
	cookie, err := r.Cookie(f.cookieName())
	if err != nil {
		return none, false
	}
	a, ok := decodeAttempt(cookie.Value)
	state := r.URL.Query().Get("state")
	if !ok || subtle.ConstantTimeCompare([]byte(a.State), []byte(state)) != 1 {
		return none, false
	}
	return a, true
}

func (f *Flow) finish(w http.ResponseWriter, r *http.Request, page, result string) {
	http.Redirect(
		w, r, f.webURL+page+"?"+resultParam+"="+result, http.StatusFound,
	)
}

// cookieName has the __Host- prefix on HTTPS, so no other subdomain can plant it.
func (f *Flow) cookieName() string {
	if f.secure {
		return "__Host-pocketIdAttempt"
	}
	return "pocketIdAttempt"
}

func (f *Flow) cookie(value string, maxAge int) *http.Cookie {
	//nolint:gosec // Secure is conditionally set based on environment
	return &http.Cookie{
		Name:   f.cookieName(),
		Value:  value,
		MaxAge: maxAge,
		// Lax, not Strict: Pocket ID sends the browser back from another host.
		SameSite: http.SameSiteLaxMode,
		HttpOnly: true,
		Secure:   f.secure,
		Path:     "/",
	}
}

// localPath keeps next on this site and falls back to the home page.
func localPath(next string) string {
	u, err := url.Parse(next)
	if err != nil || u.Scheme != "" || u.Host != "" ||
		!strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") ||
		strings.ContainsAny(next, "\\\r\n\t") {
		return "/"
	}
	return next
}
