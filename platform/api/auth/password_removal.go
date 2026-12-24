package auth

import (
	"context"
	"errors"
)

// ErrPasskeyRequired rejects removing the password of an account without a
// passkey: it would have no way left to sign in.
var ErrPasskeyRequired = errors.New("add a passkey before removing your password")

// ErrNoPassword means the account has no password to remove.
var ErrNoPassword = errors.New("your account has no password")

// ErrLastPasskey rejects removing the only passkey of an account without a
// password; email recovery still works, but sign-in would not.
var ErrLastPasskey = errors.New(
	"this is your only way to sign in: set a password before removing your last passkey",
)

// HasPassword reports whether the signed-in user has a password.
func (service *LocalService) HasPassword(
	ctx context.Context,
	accessToken string,
) (bool, error) {
	c, _, err := service.parseSessionToken(ctx, accessToken)
	if err != nil {
		return false, err
	}
	user, err := service.usersStore.GetUserByID(ctx, c.Subject)
	if err != nil {
		return false, err
	}
	return user.PasswordHash != nil, nil
}

// RemovePassword clears the password and any TOTP setup of a user with a
// passkey, after a recent sign-in, and signs them out everywhere else: the
// passkey is now their only factor.
func (service *LocalService) RemovePassword(
	ctx context.Context,
	accessToken string,
) error {
	user, err := service.passkeySession(ctx, accessToken, true)
	if err != nil {
		return err
	}
	if len(user.credentials) == 0 {
		return ErrPasskeyRequired
	}
	row, err := service.usersStore.GetUserByID(ctx, user.id)
	if err != nil {
		return err
	}
	if row.PasswordHash == nil {
		return ErrNoPassword
	}

	if err = service.usersStore.ClearPasswordHash(ctx, user.id); err != nil {
		return err
	}
	if err = service.usersStore.DeleteAllTOTPFactors(ctx, user.id); err != nil {
		return err
	}
	if err = service.usersStore.DeleteRecoveryCodes(ctx, user.id); err != nil {
		return err
	}
	if err = service.revokeAllSessions(ctx, user.id); err != nil {
		return err
	}
	service.notifyPasswordChange(ctx, user.email, "Your password was removed",
		"The password on your account was removed. You now sign in with your "+
			"passkey. If this wasn't you, recover your account by email.")
	return nil
}

// setFirstPassword sets the password of a passwordless account. Its session is
// passkey-authenticated, so no current password is asked, but the sign-in must
// be recent.
func (service *LocalService) setFirstPassword(
	ctx context.Context,
	accessToken, newPassword string,
) error {
	user, err := service.passkeySession(ctx, accessToken, true)
	if err != nil {
		return err
	}
	hash, err := hashPassword(newPassword)
	if err != nil {
		return err
	}
	if err = service.usersStore.SetPasswordHash(ctx, user.id, hash); err != nil {
		return err
	}
	if err = service.revokeAllSessions(ctx, user.id); err != nil {
		return err
	}
	service.notifyPasswordChange(ctx, user.email, "A password was set on your account",
		"A password was added to your account. If this wasn't you, reset your "+
			"password and remove unknown passkeys.")
	return nil
}

// notifyPasswordChange is best effort: the change already happened.
func (service *LocalService) notifyPasswordChange(
	ctx context.Context,
	email, subject, body string,
) {
	if service.mailer == nil {
		return
	}
	_ = service.mailer.SendTo(ctx, email, subject, body)
}
