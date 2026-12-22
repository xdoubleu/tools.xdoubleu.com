package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"tools.xdoubleu.com/internal/kit/errortools"
)

const (
	signUpTTL = 15 * time.Minute
	// signUpSessionTTL bounds the restricted session that follows a link.
	signUpSessionTTL = 10 * time.Minute

	signUpScope        = "signup"
	signUpIPKeyPrefix  = "signup-ip:"
	signUpKeyPrefix    = "signup:"
	signUpRedeemPrefix = "signup-redeem-ip:"

	pgUniqueViolation = "23505"
)

// SignUpRow is a row from auth.signup_tokens.
type SignUpRow struct {
	ID     uuid.UUID
	Email  string
	UserID string
}

// signUpStore is the persistence of emailed sign-up links.
type signUpStore interface {
	CreateSignUpToken(
		ctx context.Context, email, tokenHash string, expiresAt time.Time,
	) error
	// RedeemSignUpToken atomically consumes an unused, unexpired link; it
	// returns errNotFound for an unknown, used or expired one.
	RedeemSignUpToken(ctx context.Context, tokenHash string) (*SignUpRow, error)
	// GetOpenSignUp returns a redeemed, uncompleted sign-up.
	GetOpenSignUp(ctx context.Context, id uuid.UUID) (*SignUpRow, error)
	SaveSignUpChallenge(
		ctx context.Context, id uuid.UUID, session []byte, expiresAt time.Time,
	) error
	// TakeSignUpChallenge removes and returns the unexpired challenge.
	TakeSignUpChallenge(ctx context.Context, id uuid.UUID) ([]byte, error)
	// CompleteSignUp claims the sign-up and creates its passwordless user in
	// one statement; it returns errNotFound when already completed.
	CompleteSignUp(ctx context.Context, id uuid.UUID) (*User, error)
}

var _ signUpStore = (*Repository)(nil)

func signUpRejected() error {
	return errortools.NewUnauthorizedError(errors.New("invalid or expired sign-up link"))
}

// RequestSignUp emails a sign-up link when email has no account. Every request
// counts against the IP and the email alike, and an existing account gets the
// same answer, so neither reveals whether an account exists.
func (service *LocalService) RequestSignUp(
	ctx context.Context,
	ip, email, redirectTo string,
) error {
	email = strings.ToLower(strings.TrimSpace(email))
	ipKey, emailKey := signUpIPKeyPrefix+ip, signUpKeyPrefix+email
	for _, key := range []string{ipKey, emailKey} {
		if err := service.attempts.check(ctx, key); err != nil {
			return err
		}
	}
	service.attempts.fail(ctx, ipKey)
	service.attempts.fail(ctx, emailKey)

	if _, err := service.accounts.GetUserByEmail(ctx, email); err == nil {
		return nil
	}
	token, err := generateOpaqueToken()
	if err != nil {
		return nil //nolint:nilerr //deliberately not revealing account existence
	}
	if err = service.signUps.CreateSignUpToken(
		ctx, email, hashToken(token), time.Now().Add(signUpTTL),
	); err != nil {
		return nil //nolint:nilerr //see above
	}
	if service.mailer != nil {
		_ = service.mailer.SendTo(
			ctx, email, "Finish creating your account",
			fmt.Sprintf(
				"Open this link to create your account with a passkey. It works once "+
					"and expires in %d minutes: %s?token=%s",
				int(signUpTTL.Minutes()), redirectTo, token,
			),
		)
	}
	return nil
}

// RedeemSignUp consumes the emailed link and returns a restricted access token
// that can only register the passkey creating the account, plus the verified
// email.
func (service *LocalService) RedeemSignUp(
	ctx context.Context,
	ip, token string,
) (string, string, error) {
	ipKey := signUpRedeemPrefix + ip
	if err := service.attempts.check(ctx, ipKey); err != nil {
		return "", "", err
	}
	row, err := service.signUps.RedeemSignUpToken(ctx, hashToken(token))
	if err != nil {
		if errors.Is(err, errNotFound) {
			service.attempts.fail(ctx, ipKey)
			return "", "", signUpRejected()
		}
		return "", "", err
	}
	now := time.Now()
	//nolint:exhaustruct //other RegisteredClaims fields are optional
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   row.ID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(signUpSessionTTL)),
		},
		AAL:      aal1,
		AuthTime: jwt.NewNumericDate(now),
		Scope:    signUpScope,
	})
	access, err := tok.SignedString(service.jwtSecret)
	return access, row.Email, err
}

// IsSignUpSession reports whether accessToken is a valid restricted sign-up
// session.
func (service *LocalService) IsSignUpSession(accessToken string) bool {
	_, err := service.parseSignUpToken(accessToken)
	return err == nil
}

func (service *LocalService) parseSignUpToken(accessToken string) (uuid.UUID, error) {
	c, err := service.parseClaims(accessToken)
	if err != nil || c.Scope != signUpScope {
		return uuid.Nil, errortools.NewUnauthorizedError(errors.New("invalid token"))
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil {
		return uuid.Nil, signUpRejected()
	}
	return id, nil
}

// signUpSession authenticates a restricted sign-up token and returns the
// WebAuthn identity of the account to be.
func (service *LocalService) signUpSession(
	ctx context.Context,
	accessToken string,
) (*SignUpRow, *passkeyUser, error) {
	if service.relyingParty == nil {
		return nil, nil, ErrPasskeysUnavailable
	}
	id, err := service.parseSignUpToken(accessToken)
	if err != nil {
		return nil, nil, err
	}
	row, err := service.signUps.GetOpenSignUp(ctx, id)
	if err != nil {
		if errors.Is(err, errNotFound) {
			return nil, nil, signUpRejected()
		}
		return nil, nil, err
	}
	return row, &passkeyUser{id: row.UserID, email: row.Email, credentials: nil}, nil
}

// BeginSignUp stores a challenge for the pending sign-up and returns the JSON
// options for navigator.credentials.create().
func (service *LocalService) BeginSignUp(
	ctx context.Context,
	accessToken string,
) ([]byte, error) {
	row, user, err := service.signUpSession(ctx, accessToken)
	if err != nil {
		return nil, err
	}
	creation, session, err := service.relyingParty.BeginRegistration(
		user,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
	)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(session)
	if err != nil {
		return nil, err
	}
	if err = service.signUps.SaveSignUpChallenge(
		ctx, row.ID, data, time.Now().Add(passkeyChallengeTTL),
	); err != nil {
		return nil, err
	}
	return json.Marshal(creation.Response)
}

// FinishSignUp verifies the authenticator's response against the pending
// challenge, creates the passwordless account with the passkey and swaps the
// restricted session for a normal aal2 one. The link works once.
func (service *LocalService) FinishSignUp(
	ctx context.Context,
	accessToken, name, userAgent string,
	response []byte,
) (*Passkey, string, string, error) {
	name, err := registrationName(name)
	if err != nil {
		return nil, "", "", err
	}
	row, user, err := service.signUpSession(ctx, accessToken)
	if err != nil {
		return nil, "", "", err
	}
	cred, err := service.verifySignUpRegistration(ctx, row, user, response)
	if err != nil {
		return nil, "", "", err
	}
	created, err := service.signUps.CompleteSignUp(ctx, row.ID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.Is(err, errNotFound) ||
			(errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation) {
			return nil, "", "", signUpRejected()
		}
		return nil, "", "", err
	}
	if name == "" {
		name = defaultPasskeyName(cred.Authenticator.AAGUID, userAgent)
	}
	passkey, err := service.passkeys.CreatePasskey(ctx, created.ID, name, *cred)
	if err != nil {
		return nil, "", "", err
	}
	access, err := service.mintAccessToken(created.ID, aal2)
	if err != nil {
		return nil, "", "", err
	}
	refresh, err := service.issueRefreshToken(ctx, created.ID, aal2)
	if err != nil {
		return nil, "", "", err
	}
	return passkey, access, refresh, nil
}

func (service *LocalService) verifySignUpRegistration(
	ctx context.Context,
	row *SignUpRow,
	user *passkeyUser,
	response []byte,
) (*webauthn.Credential, error) {
	data, err := service.signUps.TakeSignUpChallenge(ctx, row.ID)
	if err != nil {
		if errors.Is(err, errNotFound) {
			return nil, fmt.Errorf("%w: no pending challenge", ErrPasskeyInvalid)
		}
		return nil, err
	}
	var session webauthn.SessionData
	if err = json.Unmarshal(data, &session); err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrPasskeyInvalid, err)
	}
	cred, err := service.relyingParty.CreateCredential(user, session, parsed)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrPasskeyInvalid, err)
	}
	return cred, nil
}

func (r *Repository) CreateSignUpToken(
	ctx context.Context,
	email, tokenHash string,
	expiresAt time.Time,
) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO auth.signup_tokens (email, token_hash, expires_at)
		VALUES ($1, $2, $3)
	`, email, tokenHash, expiresAt)
	return err
}

func (r *Repository) RedeemSignUpToken(
	ctx context.Context,
	tokenHash string,
) (*SignUpRow, error) {
	var row SignUpRow
	err := r.db.QueryRow(ctx, `
		UPDATE auth.signup_tokens SET used_at = now()
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		RETURNING id, email, user_id
	`, tokenHash).Scan(&row.ID, &row.Email, &row.UserID)
	if err != nil {
		return nil, wrapNotFound(err)
	}
	return &row, nil
}

func (r *Repository) GetOpenSignUp(
	ctx context.Context,
	id uuid.UUID,
) (*SignUpRow, error) {
	var row SignUpRow
	err := r.db.QueryRow(ctx, `
		SELECT id, email, user_id FROM auth.signup_tokens
		WHERE id = $1 AND used_at IS NOT NULL AND completed_at IS NULL
	`, id).Scan(&row.ID, &row.Email, &row.UserID)
	if err != nil {
		return nil, wrapNotFound(err)
	}
	return &row, nil
}

func (r *Repository) SaveSignUpChallenge(
	ctx context.Context,
	id uuid.UUID,
	session []byte,
	expiresAt time.Time,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE auth.signup_tokens SET challenge = $2, challenge_expires_at = $3
		WHERE id = $1
	`, id, session, expiresAt)
	return err
}

func (r *Repository) TakeSignUpChallenge(
	ctx context.Context,
	id uuid.UUID,
) ([]byte, error) {
	var data []byte
	err := r.db.QueryRow(ctx, `
		WITH old AS (
			SELECT challenge FROM auth.signup_tokens
			WHERE id = $1 AND challenge_expires_at > now() FOR UPDATE
		)
		UPDATE auth.signup_tokens t SET challenge = NULL, challenge_expires_at = NULL
		FROM old WHERE t.id = $1 AND old.challenge IS NOT NULL
		RETURNING old.challenge
	`, id).Scan(&data)
	if err != nil {
		return nil, wrapNotFound(err)
	}
	return data, nil
}

func (r *Repository) CompleteSignUp(
	ctx context.Context,
	id uuid.UUID,
) (*User, error) {
	var u User
	err := r.db.QueryRow(ctx, `
		WITH claimed AS (
			UPDATE auth.signup_tokens SET completed_at = now()
			WHERE id = $1 AND used_at IS NOT NULL AND completed_at IS NULL
			RETURNING user_id, email
		)
		INSERT INTO auth.users (id, email)
		SELECT user_id, email FROM claimed
		RETURNING id, email, password_hash, created_at
	`, id).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.CreatedAt)
	if err != nil {
		return nil, wrapNotFound(err)
	}
	return &u, nil
}
