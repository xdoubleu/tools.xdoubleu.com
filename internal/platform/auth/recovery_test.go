package auth_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/kit/testhelper"
	"tools.xdoubleu.com/internal/platform/auth"
	"tools.xdoubleu.com/internal/platform/mailer"
)

type sentMail struct {
	to, subject, body string
}

// recordingMailer keeps every email, unlike capturingMailer's last body.
type recordingMailer struct {
	mu   sync.Mutex
	sent []sentMail
}

func (m *recordingMailer) Send(ctx context.Context, subject, body string) error {
	return m.SendTo(ctx, "", subject, body)
}

func (m *recordingMailer) SendTo(_ context.Context, to, subject, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, sentMail{to: to, subject: subject, body: body})
	return nil
}

func (m *recordingMailer) last() sentMail {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.sent) == 0 {
		return sentMail{to: "", subject: "", body: ""}
	}
	return m.sent[len(m.sent)-1]
}

func (m *recordingMailer) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

var _ mailer.Client = (*recordingMailer)(nil)

func newRecoveryService(
	t *testing.T,
) (*auth.LocalService, *pgxpool.Pool, *recordingMailer, string) {
	t.Helper()
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	t.Cleanup(db.Close)
	mail := &recordingMailer{mu: sync.Mutex{}, sent: nil}
	service := auth.NewService(cfg, auth.NewRepository(db), nil, nil, mail)
	return service, db, mail, seedUser(t, db)
}

// tokenIn pulls the link token out of a recovery email.
func tokenIn(t *testing.T, body string) string {
	t.Helper()
	_, after, ok := strings.Cut(body, "token=")
	require.True(t, ok, body)
	return strings.Fields(after)[0]
}

// recoverySessionFor requests a link for userID and opens it.
func recoverySessionFor(
	t *testing.T,
	service *auth.LocalService,
	mail *recordingMailer,
	userID string,
) string {
	t.Helper()
	require.NoError(t, service.RequestPasskeyRecovery(
		t.Context(), freshIP(), userID+"@example.com", "/recover",
	))
	access, err := service.RedeemPasskeyRecovery(
		t.Context(), freshIP(), tokenIn(t, mail.last().body),
	)
	require.NoError(t, err)
	return access
}

func TestPasskeyRecovery_RoundTrip(t *testing.T) {
	service, _, mail, userID := newRecoveryService(t)
	email := userID + "@example.com"
	access := recoverySessionFor(t, service, mail, userID)
	assert.Equal(t, email, mail.last().to)
	assert.True(t, service.IsRecoverySession(access))

	options, err := service.BeginPasskeyRegistration(t.Context(), access)
	require.NoError(t, err)
	passkey, newAccess, refresh, err := service.FinishRecoveryPasskeyRegistration(
		t.Context(), "203.0.113.9", access, "New phone",
		"", registrationResponse(t, options, testOrigin),
	)
	require.NoError(t, err)
	assert.Equal(t, "New phone", passkey.Name)
	assert.NotEmpty(t, refresh)

	// The result is a normal session, and the account was told.
	assert.False(t, service.IsRecoverySession(newAccess))
	user, err := service.GetUser(t.Context(), newAccess)
	require.NoError(t, err)
	assert.Equal(t, email, user.Email)
	passkeys, err := service.ListPasskeys(t.Context(), newAccess)
	require.NoError(t, err)
	assert.Len(t, passkeys, 1)

	notice := mail.last()
	assert.Equal(t, email, notice.to)
	assert.Contains(t, notice.body, "through recovery")
	assert.Contains(t, notice.body, "203.0.113.9")
}

func TestPasskeyRecovery_WorksWithoutPassword(t *testing.T) {
	service, db, mail, userID := newRecoveryService(t)
	_, err := db.Exec(t.Context(),
		`UPDATE auth.users SET password_hash = '' WHERE id = $1`, userID)
	require.NoError(t, err)

	access := recoverySessionFor(t, service, mail, userID)
	options, err := service.BeginPasskeyRegistration(t.Context(), access)
	require.NoError(t, err)
	_, newAccess, _, err := service.FinishRecoveryPasskeyRegistration(
		t.Context(), freshIP(), access, "Key",
		"", registrationResponse(t, options, testOrigin),
	)
	require.NoError(t, err)
	_, err = service.GetUser(t.Context(), newAccess)
	require.NoError(t, err)
}

func TestPasskeyRecovery_StoresOnlyTheHash(t *testing.T) {
	service, db, mail, userID := newRecoveryService(t)
	require.NoError(t, service.RequestPasskeyRecovery(
		t.Context(), freshIP(), userID+"@example.com", "/recover",
	))
	token := tokenIn(t, mail.last().body)
	sum := sha256.Sum256([]byte(token))

	var stored string
	require.NoError(t, db.QueryRow(t.Context(),
		`SELECT token_hash FROM auth.passkey_recovery_tokens WHERE user_id = $1`,
		userID).Scan(&stored))
	assert.Equal(t, hex.EncodeToString(sum[:]), stored)
	assert.NotEqual(t, token, stored)
}

func TestPasskeyRecovery_ExpiredLinkRefused(t *testing.T) {
	service, db, _, userID := newRecoveryService(t)
	raw := "expired-" + uuid.NewString()
	sum := sha256.Sum256([]byte(raw))
	_, err := db.Exec(t.Context(), `
		INSERT INTO auth.passkey_recovery_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, now() - interval '1 minute')
	`, userID, hex.EncodeToString(sum[:]))
	require.NoError(t, err)

	_, err = service.RedeemPasskeyRecovery(t.Context(), freshIP(), raw)
	require.Error(t, err)
}

func TestPasskeyRecovery_ReusedLinkRefused(t *testing.T) {
	service, _, mail, userID := newRecoveryService(t)
	require.NoError(t, service.RequestPasskeyRecovery(
		t.Context(), freshIP(), userID+"@example.com", "/recover",
	))
	token := tokenIn(t, mail.last().body)

	_, err := service.RedeemPasskeyRecovery(t.Context(), freshIP(), token)
	require.NoError(t, err)
	_, err = service.RedeemPasskeyRecovery(t.Context(), freshIP(), token)
	require.Error(t, err)
}

func TestPasskeyRecovery_UnknownEmailAnswersTheSame(t *testing.T) {
	service, _, mail, _ := newRecoveryService(t)
	require.NoError(t, service.RequestPasskeyRecovery(
		t.Context(), freshIP(), "nobody-"+uuid.NewString()+"@example.com", "/recover",
	))
	assert.Zero(t, mail.count())
}

func TestPasskeyRecovery_DeactivatedAccountGetsNoLink(t *testing.T) {
	service, db, mail, userID := newRecoveryService(t)
	_, err := db.Exec(t.Context(),
		`UPDATE auth.users SET deactivated_at = now() WHERE id = $1`, userID)
	require.NoError(t, err)
	require.NoError(t, service.RequestPasskeyRecovery(
		t.Context(), freshIP(), userID+"@example.com", "/recover",
	))
	assert.Zero(t, mail.count())
}

// requestsUntilLocked sends requests until one is refused, at most 20.
func requestsUntilLocked(
	t *testing.T,
	service *auth.LocalService,
	next func() (ip, email string),
) error {
	t.Helper()
	for range 20 {
		ip, email := next()
		if err := service.RequestPasskeyRecovery(
			t.Context(), ip, email, "/recover",
		); err != nil {
			return err
		}
	}
	return nil
}

func TestPasskeyRecovery_RateLimitedPerEmail(t *testing.T) {
	service, _, _, _ := newRecoveryService(t)
	email := "rate-" + uuid.NewString() + "@example.com"
	err := requestsUntilLocked(t, service, func() (string, string) {
		return freshIP(), email
	})
	require.ErrorIs(t, err, auth.ErrTooManyAttempts)
}

func TestPasskeyRecovery_RateLimitedPerIP(t *testing.T) {
	service, _, _, _ := newRecoveryService(t)
	ip := freshIP()
	err := requestsUntilLocked(t, service, func() (string, string) {
		return ip, "rate-" + uuid.NewString() + "@example.com"
	})
	require.ErrorIs(t, err, auth.ErrTooManyAttempts)
}

func TestPasskeyRecovery_RedeemRateLimitedPerIP(t *testing.T) {
	service, _, _, _ := newRecoveryService(t)
	ip := freshIP()
	var err error
	for range 20 {
		if _, err = service.RedeemPasskeyRecovery(
			t.Context(), ip, uuid.NewString(),
		); errorsIsTooMany(err) {
			break
		}
	}
	require.ErrorIs(t, err, auth.ErrTooManyAttempts)
}

func errorsIsTooMany(err error) bool {
	return err != nil && strings.Contains(err.Error(), auth.ErrTooManyAttempts.Error())
}

func TestPasskeyRecovery_RestrictedSessionRefusedElsewhere(t *testing.T) {
	service, _, mail, userID := newRecoveryService(t)
	access := recoverySessionFor(t, service, mail, userID)
	ctx := t.Context()

	_, err := service.GetUser(ctx, access)
	require.Error(t, err)
	require.Error(t, service.ValidateAccessToken(access))
	_, err = service.ListPasskeys(ctx, access)
	require.Error(t, err)
	require.Error(t, service.RemovePasskey(ctx, access, uuid.New()))
	require.Error(t, service.RenamePasskey(ctx, access, uuid.New(), "x"))
	require.Error(t, service.UpdatePassword(ctx, access, testPassword, "another-password"))
	_, err = service.EnrollTOTP(ctx, access)
	require.Error(t, err)
	_, hasMFA := service.HasVerifiedTOTP(ctx, access)
	assert.False(t, hasMFA)

	// The ordinary registration finish refuses it too.
	options, err := service.BeginPasskeyRegistration(ctx, access)
	require.NoError(t, err)
	_, err = service.FinishPasskeyRegistration(
		ctx, access, "Key", "", registrationResponse(t, options, testOrigin),
	)
	require.Error(t, err)
}

func TestPasskeyRecovery_NormalSessionIsNotARecoverySession(t *testing.T) {
	service, _, token := signedInToken(t)
	assert.False(t, service.IsRecoverySession(token))
	_, _, _, err := service.FinishRecoveryPasskeyRegistration(
		t.Context(), freshIP(), token, "Key", "", []byte("{}"),
	)
	require.Error(t, err)
}

func TestPasskeyRecovery_RestrictedSessionWorksOnce(t *testing.T) {
	service, _, mail, userID := newRecoveryService(t)
	access := recoverySessionFor(t, service, mail, userID)

	options, err := service.BeginPasskeyRegistration(t.Context(), access)
	require.NoError(t, err)
	_, _, _, err = service.FinishRecoveryPasskeyRegistration(
		t.Context(), freshIP(), access, "One",
		"", registrationResponse(t, options, testOrigin),
	)
	require.NoError(t, err)

	options, err = service.BeginPasskeyRegistration(t.Context(), access)
	require.NoError(t, err)
	_, _, _, err = service.FinishRecoveryPasskeyRegistration(
		t.Context(), freshIP(), access, "Two",
		"", registrationResponse(t, options, testOrigin),
	)
	require.Error(t, err)
}

func TestPasskeyRecovery_EmptyNameFallsBackToUserAgent(t *testing.T) {
	service, _, mail, userID := newRecoveryService(t)
	access := recoverySessionFor(t, service, mail, userID)
	options, err := service.BeginPasskeyRegistration(t.Context(), access)
	require.NoError(t, err)
	passkey, _, _, err := service.FinishRecoveryPasskeyRegistration(
		t.Context(), freshIP(), access, "  ", chromeOnMac,
		registrationResponse(t, options, testOrigin),
	)
	require.NoError(t, err)
	assert.Equal(t, "Chrome on macOS", passkey.Name)
}
