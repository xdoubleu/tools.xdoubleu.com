package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/golang-jwt/jwt/v5"
	"github.com/xhit/go-str2duration/v2"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/sync/singleflight"

	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/crypto"
	"tools.xdoubleu.com/internal/kit/errortools"
	"tools.xdoubleu.com/internal/models"
	"tools.xdoubleu.com/internal/platform/mailer"
)

// SignInRenderFunc renders the sign-in page for TemplateAccess.
type SignInRenderFunc func(w http.ResponseWriter, r *http.Request, redirectURL string)

// appUsersStore is an interface so tests can fake individual failures.
type appUsersStore interface {
	Upsert(ctx context.Context, id, email string) error
	GetByID(ctx context.Context, id string) (*models.User, error)
	GetAll(ctx context.Context) ([]models.User, error)
}

// OAuth2TokenResolver resolves a fosite opaque access token to a user ID. It is
// set by cmd/api to avoid an import cycle with internal/platform/identity/oauth2as.
type OAuth2TokenResolver interface {
	ResolveAccessToken(ctx context.Context, token string) (userID string, err error)
}

type claims struct {
	jwt.RegisteredClaims
	AAL string `json:"aal"`
	// AuthTime is when the user last signed in; refreshing keeps it.
	AuthTime *jwt.NumericDate `json:"auth_time,omitempty"`
	// Scope is set on a restricted session; only passkey registration accepts it.
	Scope string `json:"scope,omitempty"`
}

const (
	aal1 = "aal1"
	aal2 = "aal2"

	passwordResetTTL  = time.Hour
	minPasswordLength = 8
	refreshTokenBytes = 32
	recoveryCodeBytes = 10
)

// LocalService is the self-hosted bcrypt + TOTP + JWT auth Service.
type LocalService struct {
	accounts       accountStore
	sessions       sessionStore
	totp           totpStore
	recoveryCodes  recoveryCodeStore
	passwordResets passwordResetStore
	passkeys       passkeyStore
	challenges     passkeyChallengeStore
	recoveries     passkeyRecoveryStore
	signUps        signUpStore
	jwtSecret      []byte
	sealer         *crypto.Sealer
	mailer         mailer.Client
	webURL         string
	// relyingParty is nil when WEB_URL gives no usable RP ID.
	relyingParty     *webauthn.WebAuthn
	useSecureCookies bool
	accessExpiry     string
	refreshExpiry    string
	appUsersRepo     appUsersStore
	userCache        *userCache
	attempts         *attemptLimiter
	// resolveGroup coalesces concurrent cache misses for the same token.
	resolveGroup singleflight.Group
	// SignInRenderer is set by cmd/api to avoid an import cycle with package main.
	SignInRenderer SignInRenderFunc
	// OAuth2TokenResolver may be nil: then only local session JWTs resolve.
	OAuth2TokenResolver OAuth2TokenResolver
	// PwnedRangeURL is the breached-password range API; empty disables the check.
	PwnedRangeURL string
}

var _ Service = (*LocalService)(nil)

func NewService(
	cfg config.Config,
	store *Repository,
	appUsersRepo appUsersStore,
	sealer *crypto.Sealer,
	mailerClient mailer.Client,
) *LocalService {
	// golang-jwt accepts an empty HMAC key, which would make sessions forgeable.
	if cfg.Env == config.ProdEnv && cfg.JWTSecret == "" {
		panic("auth: JWT_SECRET must be set in production")
	}
	relyingParty, _ := newRelyingParty(cfg.WebURL)
	return &LocalService{
		relyingParty:     relyingParty,
		accounts:         store,
		sessions:         store,
		totp:             store,
		recoveryCodes:    store,
		passwordResets:   store,
		passkeys:         store,
		challenges:       store,
		recoveries:       store,
		signUps:          store,
		jwtSecret:        []byte(cfg.JWTSecret),
		sealer:           sealer,
		mailer:           mailerClient,
		webURL:           cfg.WebURL,
		useSecureCookies: cfg.Env == config.ProdEnv,
		accessExpiry:     cfg.AccessExpiry,
		refreshExpiry:    cfg.RefreshExpiry,
		appUsersRepo:     appUsersRepo,
		userCache: newUserCache(
			time.Duration(cfg.AuthCacheTTL) * time.Second,
		),
		attempts:            newAttemptLimiter(failureStoreFor(store)),
		resolveGroup:        singleflight.Group{},
		SignInRenderer:      nil,
		OAuth2TokenResolver: nil,
		PwnedRangeURL:       pwnedURLFor(cfg.Env),
	}
}

// pwnedURLFor leaves the breached-password check off in tests, which must not
// call out.
func pwnedURLFor(env string) string {
	if env == config.TestEnv {
		return ""
	}
	return defaultRangeEndpoint
}

// failureStoreFor persists lockouts in the repository when there is one, so
// they survive restarts and are shared across replicas.
func failureStoreFor(store *Repository) failureStore {
	if store != nil {
		return store
	}
	return newMemoryFailures()
}

// InvalidateUserCache drops every cached user; call it after role or
// app-access changes.
func (service *LocalService) InvalidateUserCache() {
	service.userCache.clear()
}

func (service *LocalService) GetAllUsers(
	ctx context.Context,
) ([]models.User, error) {
	if service.appUsersRepo != nil {
		return service.appUsersRepo.GetAll(ctx)
	}
	return []models.User{}, nil
}

// generateOpaqueToken returns a random hex token; store only its SHA-256.
func generateOpaqueToken() (string, error) {
	buf := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (service *LocalService) mintAccessToken(userID, aal string) (string, error) {
	return service.mintAccessTokenAt(userID, aal, time.Now())
}

func (service *LocalService) mintAccessTokenAt(
	userID, aal string,
	authTime time.Time,
) (string, error) {
	ttl, err := str2duration.ParseDuration(service.accessExpiry)
	if err != nil {
		return "", err
	}
	now := time.Now()
	//nolint:exhaustruct //other RegisteredClaims fields are optional
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
		AAL:      aal,
		AuthTime: jwt.NewNumericDate(authTime),
	})
	return tok.SignedString(service.jwtSecret)
}

// parseAccessToken parses a full session token; a restricted one is refused.
func (service *LocalService) parseAccessToken(accessToken string) (*claims, error) {
	c, err := service.parseClaims(accessToken)
	if err != nil {
		return nil, err
	}
	if c.Scope != "" {
		return nil, errortools.NewUnauthorizedError(errors.New("invalid token"))
	}
	return c, nil
}

func (service *LocalService) parseClaims(accessToken string) (*claims, error) {
	var c claims
	token, err := jwt.ParseWithClaims(
		accessToken, &c,
		func(_ *jwt.Token) (any, error) { return service.jwtSecret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Name}),
	)
	if err != nil || !token.Valid {
		return nil, errortools.NewUnauthorizedError(errors.New("invalid token"))
	}
	return &c, nil
}

// ValidateAccessToken checks a session token's signature and expiry only, for
// callers that route an MFA user to the challenge themselves.
func (service *LocalService) ValidateAccessToken(accessToken string) error {
	_, err := service.parseAccessToken(accessToken)
	return err
}

// bcryptCost is the cost of every stored password and recovery-code hash.
const bcryptCost = 12

//nolint:gochecknoglobals //computed once, read-only
var dummyPasswordHash = sync.OnceValue(func() []byte {
	hash, _ := bcrypt.GenerateFromPassword([]byte("unused"), bcryptCost)
	return hash
})

// ErrWrongCredential rejects a step-up check: a wrong current password, MFA
// code or recovery code.
var ErrWrongCredential = errors.New("current password or code is incorrect")

// ErrUserNotFound means no such user.
var ErrUserNotFound = errors.New("auth: user not found")

// ErrPasswordTooShort rejects a new password under minPasswordLength.
var ErrPasswordTooShort = fmt.Errorf(
	"password must be at least %d characters", minPasswordLength,
)

// errMFARequired rejects a pre-MFA (aal1) token of a user with a verified
// TOTP factor.
var errMFARequired = errortools.NewUnauthorizedError(errors.New("mfa required"))

// parseSessionToken parses a session access token, refusing an aal1 token once
// the user has a verified factor. It reports whether that factor exists.
func (service *LocalService) parseSessionToken(
	ctx context.Context,
	accessToken string,
) (*claims, bool, error) {
	c, err := service.parseAccessToken(accessToken)
	if err != nil {
		return nil, false, err
	}
	hasMFA, err := service.hasVerifiedFactor(ctx, c.Subject)
	if err != nil {
		return nil, false, err
	}
	if hasMFA && c.AAL != aal2 {
		passwordless, plErr := service.isPasswordless(ctx, c.Subject)
		if plErr != nil {
			return nil, false, plErr
		}
		if passwordless {
			return c, false, nil
		}
		return nil, false, errMFARequired
	}
	return c, hasMFA, nil
}

// requireMFAIfEnrolled refuses a non-aal2 credential once userID has a
// verified factor.
func (service *LocalService) requireMFAIfEnrolled(
	ctx context.Context,
	userID, aal string,
) error {
	if aal == aal2 {
		return nil
	}
	hasMFA, err := service.hasVerifiedFactor(ctx, userID)
	if err != nil {
		return err
	}
	if !hasMFA {
		return nil
	}
	passwordless, err := service.isPasswordless(ctx, userID)
	if err != nil {
		return err
	}
	if passwordless {
		return nil
	}
	return errMFARequired
}

// isPasswordless reports a passkey-only account. Its passkey is the strong
// factor, so it never needs TOTP and is treated as aal2.
func (service *LocalService) isPasswordless(
	ctx context.Context,
	userID string,
) (bool, error) {
	user, err := service.accounts.GetUserByID(ctx, userID)
	if err != nil {
		return false, err
	}
	return user.PasswordHash == nil, nil
}

// hasVerifiedFactor fails closed: only a not-found result means no factor.
func (service *LocalService) hasVerifiedFactor(
	ctx context.Context,
	userID string,
) (bool, error) {
	_, err := service.totp.GetVerifiedTOTPFactor(ctx, userID)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, errNotFound) {
		return false, nil
	}
	return false, err
}

func (service *LocalService) issueRefreshToken(
	ctx context.Context,
	userID, aal string,
) (string, error) {
	return service.issueRefreshTokenAt(ctx, userID, aal, time.Now())
}

func (service *LocalService) issueRefreshTokenAt(
	ctx context.Context,
	userID, aal string,
	authTime time.Time,
) (string, error) {
	ttl, err := str2duration.ParseDuration(service.refreshExpiry)
	if err != nil {
		return "", err
	}
	token, err := generateOpaqueToken()
	if err != nil {
		return "", err
	}
	if err = service.sessions.CreateRefreshToken(
		ctx, userID, hashToken(token), aal, authTime, time.Now().Add(ttl),
	); err != nil {
		return "", err
	}
	return token, nil
}

func (service *LocalService) SignInWithEmail(
	ctx context.Context,
	email, password string,
) (*string, *string, error) {
	invalidCreds := errortools.NewUnauthorizedError(errors.New("invalid credentials"))

	// Keyed by email, known or not, so a lockout reveals nothing either.
	attemptKey := "signin:" + strings.ToLower(strings.TrimSpace(email))
	if err := service.attempts.check(ctx, attemptKey); err != nil {
		return nil, nil, err
	}

	user, err := service.accounts.GetUserByEmail(ctx, email)
	if err != nil {
		// Same bcrypt cost as a real account, so timing doesn't reveal which
		// emails are registered.
		_ = bcrypt.CompareHashAndPassword(dummyPasswordHash(), []byte(password))
		service.attempts.fail(ctx, attemptKey)
		return nil, nil, invalidCreds
	}

	// A passwordless account pays the same bcrypt cost, so it looks like any
	// other wrong password.
	if user.PasswordHash == nil {
		_ = bcrypt.CompareHashAndPassword(dummyPasswordHash(), []byte(password))
		service.attempts.fail(ctx, attemptKey)
		return nil, nil, invalidCreds
	}

	if user.Deactivated || bcrypt.CompareHashAndPassword(
		[]byte(*user.PasswordHash), []byte(password),
	) != nil {
		service.attempts.fail(ctx, attemptKey)
		return nil, nil, invalidCreds
	}
	service.attempts.succeed(ctx, attemptKey)

	service.upgradePasswordHash(ctx, user.ID, *user.PasswordHash, password)

	accessToken, err := service.mintAccessToken(user.ID, aal1)
	if err != nil {
		return nil, nil, err
	}
	refreshToken, err := service.issueRefreshToken(ctx, user.ID, aal1)
	if err != nil {
		return nil, nil, err
	}

	return &accessToken, &refreshToken, nil
}

// upgradePasswordHash rehashes a hash below bcryptCost after a successful
// sign-in. Best effort: a failure keeps the old, still valid hash.
func (service *LocalService) upgradePasswordHash(
	ctx context.Context,
	userID, hash, password string,
) {
	if cost, err := bcrypt.Cost([]byte(hash)); err != nil || cost >= bcryptCost {
		return
	}
	upgraded, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return
	}
	_ = service.accounts.SetPasswordHash(ctx, userID, string(upgraded))
}

func (service *LocalService) GetUser(
	ctx context.Context,
	accessToken string,
) (*models.User, error) {
	c, hasMFA, err := service.parseSessionToken(ctx, accessToken)
	if err != nil {
		return nil, err
	}

	row, err := service.accounts.GetUserByID(ctx, c.Subject)
	if err != nil {
		return nil, err
	}
	if row.Deactivated {
		return nil, errortools.NewUnauthorizedError(errors.New("account is deactivated"))
	}

	return &models.User{
		ID:          row.ID,
		Email:       row.Email,
		Role:        models.RoleUser,
		AppAccess:   []string{},
		WriteAccess: []string{},
		PrincipalID: "",
		HasMFA:      hasMFA,
		DisplayName: "",
	}, nil
}

func (service *LocalService) SignInWithRefreshToken(
	ctx context.Context,
	refreshToken string,
) (*string, *string, error) {
	row, err := service.sessions.GetRefreshTokenByHash(ctx, hashToken(refreshToken))
	if err != nil {
		return nil, nil, errortools.NewUnauthorizedError(
			errors.New("invalid refresh token"),
		)
	}
	if time.Now().After(row.ExpiresAt) {
		_, _ = service.sessions.DeleteRefreshToken(ctx, row.ID)
		return nil, nil, errortools.NewUnauthorizedError(
			errors.New("refresh token expired"),
		)
	}

	// Rotate: the old token is single-use, so only the caller that deletes it
	// gets new tokens.
	deleted, err := service.sessions.DeleteRefreshToken(ctx, row.ID)
	if err != nil {
		return nil, nil, err
	}
	if !deleted {
		return nil, nil, errortools.NewUnauthorizedError(
			errors.New("refresh token already used"),
		)
	}

	if err = service.requireMFAIfEnrolled(ctx, row.UserID, row.AAL); err != nil {
		return nil, nil, err
	}

	newRefreshToken, err := service.issueRefreshTokenAt(
		ctx, row.UserID, row.AAL, row.AuthTime,
	)
	if err != nil {
		return nil, nil, err
	}

	accessToken, err := service.mintAccessTokenAt(row.UserID, row.AAL, row.AuthTime)
	if err != nil {
		return nil, nil, err
	}

	return &accessToken, &newRefreshToken, nil
}

// RefreshSession rotates tokens and returns the user plus cookies. A nil user
// with nil error means rotation succeeded but the user lookup failed.
func (service *LocalService) RefreshSession(
	ctx context.Context,
	refreshToken string,
) (*models.User, *http.Cookie, *http.Cookie, error) {
	accessToken, newRefreshToken, err := service.SignInWithRefreshToken(
		ctx,
		refreshToken,
	)
	if err != nil {
		return nil, nil, nil, err
	}

	accessCookie, err := service.CreateCookie(
		models.AccessScope,
		*accessToken,
		service.accessExpiry,
		service.useSecureCookies,
	)
	if err != nil {
		return nil, nil, nil, err
	}

	refreshCookie, err := service.CreateCookie(
		models.RefreshScope,
		*newRefreshToken,
		service.refreshExpiry,
		service.useSecureCookies,
	)
	if err != nil {
		return nil, nil, nil, err
	}

	user, _ := service.GetUser(ctx, *accessToken)
	return user, accessCookie, refreshCookie, nil
}

// SignOut deletes all of the user's refresh tokens (it only receives the
// access token), signing out every session.
func (service *LocalService) SignOut(
	ctx context.Context,
	accessToken string,
	secure bool,
) (*http.Cookie, *http.Cookie, error) {
	service.userCache.evict(accessToken)

	if c, err := service.parseAccessToken(accessToken); err == nil {
		_ = service.sessions.DeleteAllRefreshTokensForUser(ctx, c.Subject)
	}

	//nolint:gosec // Secure is conditionally set based on environment
	deleteAccessTokenCookie := &http.Cookie{
		Name:     service.GetCookieName(models.AccessScope),
		Value:    "",
		MaxAge:   -1,
		SameSite: http.SameSiteLaxMode,
		HttpOnly: true,
		Secure:   secure,
		Path:     "/",
	}

	//nolint:gosec // Secure is conditionally set based on environment
	deleteRefreshTokenCookie := &http.Cookie{
		Name:     service.GetCookieName(models.RefreshScope),
		Value:    "",
		MaxAge:   -1,
		SameSite: http.SameSiteLaxMode,
		HttpOnly: true,
		Secure:   secure,
		Path:     "/",
	}

	return deleteAccessTokenCookie, deleteRefreshTokenCookie, nil
}

func (service *LocalService) GetCookieName(scope models.Scope) string {
	switch scope {
	case models.AccessScope:
		return "accessToken"
	case models.RefreshScope:
		return "refreshToken"
	default:
		panic("invalid scope")
	}
}

func (service *LocalService) CreateCookie(
	scope models.Scope,
	token string,
	expiry string,
	secure bool,
) (*http.Cookie, error) {
	ttl, err := str2duration.ParseDuration(expiry)
	if err != nil {
		return nil, err
	}

	name := service.GetCookieName(scope)

	//nolint:gosec // Secure is conditionally set based on environment
	cookie := http.Cookie{
		Name:    name,
		Value:   token,
		Expires: time.Now().Add(ttl),
		// Lax, not Strict: the MCP OAuth consent flow redirects here cross-site.
		SameSite: http.SameSiteLaxMode,
		HttpOnly: true,
		Secure:   secure,
		Path:     "/",
	}

	return &cookie, nil
}

// ForgotPassword emails a reset link. Errors are swallowed so the endpoint
// never reveals whether an email has an account.
func (service *LocalService) ForgotPassword(
	ctx context.Context,
	email, redirectTo string,
) error {
	user, err := service.accounts.GetUserByEmail(ctx, email)
	if err != nil {
		return nil //nolint:nilerr //deliberately not revealing account existence
	}

	token, err := generateOpaqueToken()
	if err != nil {
		return nil //nolint:nilerr //see above
	}

	if err = service.passwordResets.CreatePasswordResetToken(
		ctx, user.ID, hashToken(token), time.Now().Add(passwordResetTTL),
	); err != nil {
		return nil //nolint:nilerr //see above
	}

	link := fmt.Sprintf("%s?token=%s", redirectTo, token)
	if service.mailer != nil {
		_ = service.mailer.SendTo(
			ctx, email, "Reset your password",
			fmt.Sprintf("Reset your password: %s", link),
		)
	}
	return nil
}

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	return string(hash), err
}

func (service *LocalService) UpdatePassword(
	ctx context.Context,
	accessToken, currentPassword, newPassword string,
) error {
	if err := checkPasswordLength(newPassword); err != nil {
		return err
	}
	if err := service.checkPasswordBreached(ctx, newPassword); err != nil {
		return err
	}

	c, _, err := service.parseSessionToken(ctx, accessToken)
	if err != nil {
		return err
	}

	user, err := service.accounts.GetUserByID(ctx, c.Subject)
	if err != nil {
		return err
	}
	// A passwordless account has no current password to prove, and its session
	// is already passkey-authenticated, so it may set a first one.
	if user.PasswordHash == nil {
		return service.setFirstPassword(ctx, accessToken, newPassword)
	}
	if bcrypt.CompareHashAndPassword(
		[]byte(*user.PasswordHash), []byte(currentPassword),
	) != nil {
		return ErrWrongCredential
	}

	hash, err := hashPassword(newPassword)
	if err != nil {
		return err
	}

	if err = service.accounts.SetPasswordHash(ctx, c.Subject, hash); err != nil {
		return err
	}

	return service.revokeAllSessions(ctx, c.Subject)
}

// revokeAllSessions signs the user out everywhere: every refresh token and
// every OAuth grant.
// DeactivateUser blocks the person's sign-in and signs them out everywhere.
func (service *LocalService) DeactivateUser(ctx context.Context, userID string) error {
	_, err := service.accounts.GetUserByID(ctx, userID)
	if errors.Is(err, errNotFound) {
		return ErrUserNotFound
	}
	if err == nil {
		err = service.accounts.SetDeactivated(ctx, userID)
	}
	if err == nil {
		err = service.revokeAllSessions(ctx, userID)
	}
	return err
}

func (service *LocalService) revokeAllSessions(
	ctx context.Context,
	userID string,
) error {
	if err := service.sessions.DeleteAllRefreshTokensForUser(
		ctx, userID,
	); err != nil {
		return err
	}
	if err := service.sessions.RevokeOAuthGrants(ctx, userID); err != nil {
		return err
	}
	service.InvalidateUserCache()
	return nil
}

// ResetPasswordWithToken consumes the reset token, sets the password and
// signs the user out everywhere.
func (service *LocalService) ResetPasswordWithToken(
	ctx context.Context,
	resetToken, newPassword string,
) error {
	if err := checkPasswordLength(newPassword); err != nil {
		return err
	}
	if err := service.checkPasswordBreached(ctx, newPassword); err != nil {
		return err
	}

	row, err := service.passwordResets.GetPasswordResetTokenByHash(
		ctx, hashToken(resetToken),
	)
	if err != nil {
		return errortools.NewUnauthorizedError(errors.New("invalid reset token"))
	}
	if row.UsedAt != nil {
		return errortools.NewUnauthorizedError(errors.New("reset token already used"))
	}
	if time.Now().After(row.ExpiresAt) {
		return errortools.NewUnauthorizedError(errors.New("reset token expired"))
	}

	// Consume first, so concurrent uses of one token can't both reset.
	consumed, err := service.passwordResets.MarkPasswordResetTokenUsed(ctx, row.ID)
	if err != nil {
		return err
	}
	if !consumed {
		return errortools.NewUnauthorizedError(errors.New("reset token already used"))
	}

	hash, err := bcrypt.GenerateFromPassword(
		[]byte(newPassword), bcryptCost,
	)
	if err != nil {
		return err
	}

	if err = service.accounts.SetPasswordHash(
		ctx, row.UserID, string(hash),
	); err != nil {
		return err
	}

	return service.revokeAllSessions(ctx, row.UserID)
}
