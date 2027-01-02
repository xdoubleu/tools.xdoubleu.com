package services

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/clients/mailer"
)

const (
	// sendWithin is all tries together: the server itself answers in 10 seconds.
	sendWithin = 8 * time.Second
)

// Mailer sends mail.
type Mailer interface {
	SendTo(ctx context.Context, to, subject, body string) error
}

// Notifications sends the mail of the apps. Whoever sends hears whether it
// worked; nothing is kept to try again later.
type Notifications struct {
	mail   Mailer
	people People
	logger *slog.Logger
}

// NewNotifications returns the rules on what they need.
func NewNotifications(mail Mailer, people People, logger *slog.Logger) *Notifications {
	return &Notifications{mail: mail, people: people, logger: logger}
}

// said logs what went wrong, and tells the asker no more than they need.
func (n *Notifications) said(ctx context.Context, who string, err error) error {
	if err == nil {
		return nil
	}
	n.logger.ErrorContext(ctx, "a message was not sent",
		slog.String("with", who), slog.Any("error", err))
	return domain.ErrUnavailable
}

// Mail sends mail for app to person, who must still have that app. An app never
// gives an address, so it can't write to just anyone.
func (n *Notifications) Mail(
	ctx context.Context, app, person, subject, text string,
) error {
	users := access.Of(app).Users
	if users == "" || !access.MaySend(app, domain.Mail) {
		return domain.ErrMaySend
	}
	ctx, cancel := context.WithTimeout(ctx, sendWithin)
	defer cancel()
	to, err := n.people.Person(ctx, person)
	if err != nil {
		return n.said(ctx, "Pocket ID", err)
	}
	if to.Email == "" || !slices.Contains(to.Groups, users) {
		return domain.ErrNoMail
	}
	return n.send(ctx, to.Email, subject, text)
}

// MailToAddress sends mail for app to a verified address, for an invite before
// the person has any app. Pocket ID has to know the address.
func (n *Notifications) MailToAddress(
	ctx context.Context, app, email, subject, text string,
) error {
	if !access.MaySend(app, domain.Mail) {
		return domain.ErrMaySend
	}
	ctx, cancel := context.WithTimeout(ctx, sendWithin)
	defer cancel()
	to, err := n.people.ByEmail(ctx, email)
	if err != nil {
		return n.said(ctx, "Pocket ID", err)
	}
	if to.Email == "" {
		return domain.ErrNoMail
	}
	return n.send(ctx, to.Email, subject, text)
}

func (n *Notifications) send(
	ctx context.Context, to, subject, text string,
) error {
	err := n.mail.SendTo(ctx, to, subject, text)
	if errors.Is(err, mailer.ErrNotConfigured) {
		return domain.ErrNotSetUp
	}
	return n.said(ctx, "mail", err)
}
