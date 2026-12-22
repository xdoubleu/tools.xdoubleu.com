package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"tools.xdoubleu.com/internal/kit/errortools"
)

const (
	passkeyRecoveryTTL = 15 * time.Minute
	// recoverySessionTTL bounds the restricted session that follows a link.
	recoverySessionTTL = 10 * time.Minute

	recoveryScope        = "recovery"
	recoveryIPKeyPrefix  = "recover-ip:"
	recoveryKeyPrefix    = "recover:"
	recoveryRedeemPrefix = "recover-redeem-ip:"
)

// PasskeyRecoveryRow is a row from auth.passkey_recovery_tokens.
type PasskeyRecoveryRow struct {
	ID     uuid.UUID
	UserID string
}

// passkeyRecoveryStore is the persistence of emailed recovery links.
type passkeyRecoveryStore interface {
	CreatePasskeyRecoveryToken(
		ctx context.Context, userID, tokenHash string, expiresAt time.Time,
	) error
	// RedeemPasskeyRecoveryToken atomically consumes an unused, unexpired link;
	// it returns errNotFound for an unknown, used or expired one.
	RedeemPasskeyRecoveryToken(
		ctx context.Context, tokenHash string,
	) (*PasskeyRecoveryRow, error)
	// CompletePasskeyRecovery reports whether this call finished the recovery.
	CompletePasskeyRecovery(ctx context.Context, id uuid.UUID) (bool, error)
}

var _ passkeyRecoveryStore = (*Repository)(nil)

func recoveryRejected() error {
	return errortools.NewUnauthorizedError(errors.New("invalid or expired recovery link"))
}

// RequestPasskeyRecovery emails a recovery link when email has an account.
// Every request counts against the IP and the email alike, known or not, so
// neither the answer nor a lockout reveals whether an account exists.
func (service *LocalService) RequestPasskeyRecovery(
	ctx context.Context,
	ip, email, redirectTo string,
) error {
	email = strings.ToLower(strings.TrimSpace(email))
	ipKey, emailKey := recoveryIPKeyPrefix+ip, recoveryKeyPrefix+email
	for _, key := range []string{ipKey, emailKey} {
		if err := service.attempts.check(ctx, key); err != nil {
			return err
		}
	}
	service.attempts.fail(ctx, ipKey)
	service.attempts.fail(ctx, emailKey)

	user, err := service.accounts.GetUserByEmail(ctx, email)
	if err != nil || user.Deactivated {
		return nil //nolint:nilerr //deliberately not revealing account existence
	}
	token, err := generateOpaqueToken()
	if err != nil {
		return nil //nolint:nilerr //see above
	}
	if err = service.recoveries.CreatePasskeyRecoveryToken(
		ctx, user.ID, hashToken(token), time.Now().Add(passkeyRecoveryTTL),
	); err != nil {
		return nil //nolint:nilerr //see above
	}
	if service.mailer != nil {
		_ = service.mailer.SendTo(
			ctx, user.Email, "Recover your account",
			fmt.Sprintf(
				"Open this link to add a new passkey. It works once and expires in "+
					"%d minutes: %s?token=%s",
				int(passkeyRecoveryTTL.Minutes()), redirectTo, token,
			),
		)
	}
	return nil
}

// RedeemPasskeyRecovery consumes the emailed link and returns a restricted
// access token that can only register a passkey.
func (service *LocalService) RedeemPasskeyRecovery(
	ctx context.Context,
	ip, token string,
) (string, error) {
	ipKey := recoveryRedeemPrefix + ip
	if err := service.attempts.check(ctx, ipKey); err != nil {
		return "", err
	}
	row, err := service.recoveries.RedeemPasskeyRecoveryToken(ctx, hashToken(token))
	if err != nil {
		if errors.Is(err, errNotFound) {
			service.attempts.fail(ctx, ipKey)
			return "", recoveryRejected()
		}
		return "", err
	}
	user, err := service.accounts.GetUserByID(ctx, row.UserID)
	if err != nil {
		return "", err
	}
	if user.Deactivated {
		return "", recoveryRejected()
	}
	return service.mintRecoveryToken(row)
}

func (service *LocalService) mintRecoveryToken(
	row *PasskeyRecoveryRow,
) (string, error) {
	now := time.Now()
	//nolint:exhaustruct //other RegisteredClaims fields are optional
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        row.ID.String(),
			Subject:   row.UserID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(recoverySessionTTL)),
		},
		AAL:      aal1,
		AuthTime: jwt.NewNumericDate(now),
		Scope:    recoveryScope,
	})
	return tok.SignedString(service.jwtSecret)
}

// parseRecoveryToken returns the claims of a restricted session token.
func (service *LocalService) parseRecoveryToken(accessToken string) (*claims, error) {
	c, err := service.parseClaims(accessToken)
	if err != nil {
		return nil, err
	}
	if c.Scope != recoveryScope {
		return nil, errortools.NewUnauthorizedError(errors.New("invalid token"))
	}
	return c, nil
}

// IsRecoverySession reports whether accessToken is a valid restricted session.
func (service *LocalService) IsRecoverySession(accessToken string) bool {
	_, err := service.parseRecoveryToken(accessToken)
	return err == nil
}

// FinishRecoveryPasskeyRegistration verifies the authenticator's response for a
// restricted session, stores the passkey and swaps the session for a normal
// aal2 one: the passkey is the sign-in. The restricted session works once. The
// account is emailed that a passkey was added through recovery.
func (service *LocalService) FinishRecoveryPasskeyRegistration(
	ctx context.Context,
	ip, accessToken, name, userAgent string,
	response []byte,
) (*Passkey, string, string, error) {
	name, err := registrationName(name)
	if err != nil {
		return nil, "", "", err
	}
	user, c, err := service.recoverySession(ctx, accessToken)
	if err != nil {
		return nil, "", "", err
	}
	cred, err := service.verifyPasskeyRegistration(ctx, user, response)
	if err != nil {
		return nil, "", "", err
	}
	recoveryID, err := uuid.Parse(c.ID)
	if err != nil {
		return nil, "", "", recoveryRejected()
	}
	done, err := service.recoveries.CompletePasskeyRecovery(ctx, recoveryID)
	if err != nil {
		return nil, "", "", err
	}
	if !done {
		return nil, "", "", recoveryRejected()
	}
	if name == "" {
		name = defaultPasskeyName(cred.Authenticator.AAGUID, userAgent)
	}
	passkey, err := service.passkeys.CreatePasskey(ctx, user.id, name, *cred)
	if err != nil {
		return nil, "", "", err
	}

	access, err := service.mintAccessToken(user.id, aal2)
	if err != nil {
		return nil, "", "", err
	}
	refresh, err := service.issueRefreshToken(ctx, user.id, aal2)
	if err != nil {
		return nil, "", "", err
	}
	if service.mailer != nil {
		_ = service.mailer.SendTo(
			ctx, user.email, "A new passkey was added to your account",
			fmt.Sprintf(
				"A new passkey was added through recovery at %s from IP %s. "+
					"If this wasn't you, remove it in your account settings.",
				time.Now().UTC().Format(time.RFC1123), ip,
			),
		)
	}
	return passkey, access, refresh, nil
}

// recoverySession authenticates a restricted session token.
func (service *LocalService) recoverySession(
	ctx context.Context,
	accessToken string,
) (*passkeyUser, *claims, error) {
	if service.relyingParty == nil {
		return nil, nil, ErrPasskeysUnavailable
	}
	c, err := service.parseRecoveryToken(accessToken)
	if err != nil {
		return nil, nil, err
	}
	user, err := service.loadPasskeyUser(ctx, c.Subject)
	if err != nil {
		return nil, nil, err
	}
	return user, c, nil
}

func (r *Repository) CreatePasskeyRecoveryToken(
	ctx context.Context,
	userID, tokenHash string,
	expiresAt time.Time,
) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO auth.passkey_recovery_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
	`, userID, tokenHash, expiresAt)
	return err
}

func (r *Repository) RedeemPasskeyRecoveryToken(
	ctx context.Context,
	tokenHash string,
) (*PasskeyRecoveryRow, error) {
	var row PasskeyRecoveryRow
	err := r.db.QueryRow(ctx, `
		UPDATE auth.passkey_recovery_tokens SET used_at = now()
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		RETURNING id, user_id
	`, tokenHash).Scan(&row.ID, &row.UserID)
	if err != nil {
		return nil, wrapNotFound(err)
	}
	return &row, nil
}

func (r *Repository) CompletePasskeyRecovery(
	ctx context.Context,
	id uuid.UUID,
) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE auth.passkey_recovery_tokens SET completed_at = now()
		WHERE id = $1 AND completed_at IS NULL
	`, id)
	return tag.RowsAffected() == 1, err
}
