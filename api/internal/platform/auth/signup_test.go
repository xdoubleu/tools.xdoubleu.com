package auth_test

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/kit/testhelper"
	"tools.xdoubleu.com/internal/platform/auth"
)

func newSignUpService(
	t *testing.T,
) (*auth.LocalService, *pgxpool.Pool, *recordingMailer) {
	t.Helper()
	cfg := testhelper.NewTestConfig()
	db := testhelper.ConnectTestDB(cfg.DBDsn)
	t.Cleanup(db.Close)
	mail := &recordingMailer{mu: sync.Mutex{}, sent: nil}
	return auth.NewService(cfg, auth.NewRepository(db), nil, nil, mail), db, mail
}

func newSignUpEmail() string { return uuid.NewString() + "@example.com" }

// signUpSessionFor requests a link for email and opens it.
func signUpSessionFor(
	t *testing.T,
	service *auth.LocalService,
	mail *recordingMailer,
	email string,
) string {
	t.Helper()
	require.NoError(t, service.RequestSignUp(t.Context(), freshIP(), email, "/sign-up"))
	access, got, err := service.RedeemSignUp(
		t.Context(), freshIP(), tokenIn(t, mail.last().body),
	)
	require.NoError(t, err)
	assert.Equal(t, email, got)
	return access
}

func TestSignUp_PasswordlessEndToEnd(t *testing.T) {
	service, db, mail := newSignUpService(t)
	email := newSignUpEmail()
	access := signUpSessionFor(t, service, mail, email)
	assert.Equal(t, email, mail.last().to)
	assert.True(t, service.IsSignUpSession(access))
	assert.False(t, service.IsRecoverySession(access))

	options, err := service.BeginSignUp(t.Context(), access)
	require.NoError(t, err)
	response, key := registrationResponseWithKey(t, options, testOrigin)
	passkey, newAccess, refresh, err := service.FinishSignUp(
		t.Context(), access, "Laptop", "", response,
	)
	require.NoError(t, err)
	assert.Equal(t, "Laptop", passkey.Name)
	assert.NotEmpty(t, refresh)

	assert.False(t, service.IsSignUpSession(newAccess))
	user, err := service.GetUser(t.Context(), newAccess)
	require.NoError(t, err)
	assert.Equal(t, email, user.Email)
	var hashIsNull bool
	require.NoError(t, db.QueryRow(t.Context(),
		`SELECT password_hash IS NULL FROM auth.users WHERE id = $1`, user.ID,
	).Scan(&hashIsNull))
	assert.True(t, hashIsNull)

	// The passkey signs in again, no password involved.
	_, _, err = service.SignInWithEmail(t.Context(), email, "")
	require.Error(t, err)
	signed, _, err := signInOnce(t, service, freshIP(), key, testOrigin, user.ID, 0)
	require.NoError(t, err)
	got, err := service.GetUser(t.Context(), *signed)
	require.NoError(t, err)
	assert.Equal(t, email, got.Email)
}

func TestSignUp_ExistingEmailGetsNoLinkAndNoError(t *testing.T) {
	service, _, mail, userID := newRecoveryService(t)
	require.NoError(t, service.RequestSignUp(
		t.Context(), freshIP(), userID+"@example.com", "/sign-up",
	))
	assert.Equal(t, 0, mail.count())
}

func TestSignUp_AccountCreatedAfterRequestIsRejected(t *testing.T) {
	service, db, mail := newSignUpService(t)
	email := newSignUpEmail()
	access := signUpSessionFor(t, service, mail, email)
	options, err := service.BeginSignUp(t.Context(), access)
	require.NoError(t, err)
	_, err = db.Exec(t.Context(),
		`INSERT INTO auth.users (email, password_hash) VALUES ($1, 'x')`, email)
	require.NoError(t, err)

	_, _, _, err = service.FinishSignUp(
		t.Context(), access, "", "", registrationResponse(t, options, testOrigin),
	)
	require.Error(t, err)
}

func TestSignUp_LinkWorksOnce(t *testing.T) {
	service, _, mail := newSignUpService(t)
	email := newSignUpEmail()
	require.NoError(t, service.RequestSignUp(t.Context(), freshIP(), email, "/s"))
	token := tokenIn(t, mail.last().body)

	_, _, err := service.RedeemSignUp(t.Context(), freshIP(), token)
	require.NoError(t, err)
	_, _, err = service.RedeemSignUp(t.Context(), freshIP(), token)
	require.Error(t, err)
}

func TestSignUp_ExpiredOrUnknownLink(t *testing.T) {
	service, db, mail := newSignUpService(t)
	email := newSignUpEmail()
	require.NoError(t, service.RequestSignUp(t.Context(), freshIP(), email, "/s"))
	_, err := db.Exec(t.Context(),
		`UPDATE auth.signup_tokens SET expires_at = $2 WHERE email = $1`,
		email, time.Now().Add(-time.Minute))
	require.NoError(t, err)

	_, _, err = service.RedeemSignUp(t.Context(), freshIP(), tokenIn(t, mail.last().body))
	require.Error(t, err)
	_, _, err = service.RedeemSignUp(t.Context(), freshIP(), "nope")
	require.Error(t, err)
}

func TestSignUp_FinishNeedsChallengeAndWorksOnce(t *testing.T) {
	service, _, mail := newSignUpService(t)
	access := signUpSessionFor(t, service, mail, newSignUpEmail())

	_, _, _, err := service.FinishSignUp(t.Context(), access, "", "", []byte("{}"))
	require.ErrorIs(t, err, auth.ErrPasskeyInvalid)

	options, err := service.BeginSignUp(t.Context(), access)
	require.NoError(t, err)
	response := registrationResponse(t, options, testOrigin)
	_, _, _, err = service.FinishSignUp(t.Context(), access, "", "", response)
	require.NoError(t, err)
	_, _, _, err = service.FinishSignUp(t.Context(), access, "", "", response)
	require.Error(t, err)
	_, err = service.BeginSignUp(t.Context(), access)
	require.Error(t, err)
}

func TestSignUp_RejectsOtherSessions(t *testing.T) {
	service, _, mail, userID := newRecoveryService(t)
	_, err := service.BeginSignUp(t.Context(), "garbage")
	require.Error(t, err)

	// A recovery session is not a sign-up session.
	recovery := recoverySessionFor(t, service, mail, userID)
	_, err = service.BeginSignUp(t.Context(), recovery)
	require.Error(t, err)
}

func TestSignUp_RequestIsRateLimited(t *testing.T) {
	service, _, _ := newSignUpService(t)
	ip := freshIP()
	email := newSignUpEmail()
	var err error
	for range 50 {
		if err = service.RequestSignUp(t.Context(), ip, email, "/s"); err != nil {
			break
		}
	}
	require.Error(t, err)
}
