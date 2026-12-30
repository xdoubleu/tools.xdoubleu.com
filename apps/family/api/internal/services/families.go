// Package services holds the rules of Family.
package services

import (
	"context"
	"fmt"
	"log/slog"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/family/api/internal/domain"
)

// maxInvites is how many invites a family can have open.
const maxInvites = 20

// familyURL is where someone accepts an invite.
const familyURL = "https://family.xdoubleu.com"

// mailTimeout keeps an unreachable Connections from holding up an invite.
const mailTimeout = 5 * time.Second

// Mailer sends the invite email through Connections.
type Mailer interface {
	MailToAddress(ctx context.Context, email, subject, text string) error
}

// Person is who asks. Email is empty until Pocket ID has verified it.
type Person struct{ ID, Email string }

// Overview is what someone sees of their family.
type Overview struct {
	Members  []string
	Sent     []domain.Invite
	Received []domain.Invite
}

// Store keeps the families and the invites.
type Store interface {
	// Find returns the family of a person; ok is false for someone without one.
	Find(ctx context.Context, userID string) (family domain.Family, ok bool, err error)
	// Ensure gives someone without a family one of their own.
	Ensure(ctx context.Context, userID string) error
	// Sent returns the open invites to the family of a person.
	Sent(ctx context.Context, userID string) ([]domain.Invite, error)
	// Received returns the open invites for an email address.
	Received(ctx context.Context, email string) ([]domain.Invite, error)
	// Invite adds an invite to the family of a person, up to limit.
	Invite(ctx context.Context, userID, email string, limit int) error
	// Withdraw removes an invite to the family of a person.
	Withdraw(ctx context.Context, userID string, id uuid.UUID) error
	// Accept uses up an invite for email and moves the person to its family.
	Accept(ctx context.Context, userID, email string, id uuid.UUID) error
	// Decline removes an invite for email.
	Decline(ctx context.Context, email string, id uuid.UUID) error
	// Leave takes a person out of the family they share with others.
	Leave(ctx context.Context, userID string) error
}

// Families is what people and apps can do with families.
type Families struct {
	repo   Store
	mailer Mailer
	logger *slog.Logger
}

// New returns the rules on the stored families. mailer may be nil to send none.
func New(repo Store, mailer Mailer, logger *slog.Logger) *Families {
	return &Families{repo: repo, mailer: mailer, logger: logger}
}

// Of returns the family of a person. Everyone has one, also alone.
func (s *Families) Of(ctx context.Context, userID string) (domain.Family, error) {
	family, ok, err := s.repo.Find(ctx, userID)
	if err != nil || ok {
		return family, err
	}
	if err = s.repo.Ensure(ctx, userID); err != nil {
		return family, err
	}
	family, _, err = s.repo.Find(ctx, userID)
	return family, err
}

// Overview returns the family of who, and the invites to it and to them.
func (s *Families) Overview(ctx context.Context, who Person) (Overview, error) {
	var seen Overview
	family, err := s.Of(ctx, who.ID)
	if err != nil {
		return seen, err
	}
	seen.Members = family.Members
	if seen.Sent, err = s.repo.Sent(ctx, who.ID); err != nil || who.Email == "" {
		return seen, err
	}
	seen.Received, err = s.repo.Received(ctx, normal(who.Email))
	// An invite from their own family has nothing left to offer.
	seen.Received = slices.DeleteFunc(seen.Received, func(i domain.Invite) bool {
		return slices.Contains(family.Members, i.FromUserID)
	})
	return seen, err
}

// Invite asks whoever has this email address to join the family of who. It
// doesn't tell whether anyone has.
func (s *Families) Invite(ctx context.Context, who Person, email string) error {
	email = normal(email)
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || email == normal(who.Email) {
		return domain.ErrEmail
	}
	if err = s.repo.Invite(ctx, who.ID, email, maxInvites); err != nil {
		return err
	}
	s.sendInvite(ctx, who, email)
	return nil
}

// sendInvite tells the address about the open invite. The invite is already
// stored, so a mail that doesn't go out doesn't fail the request.
func (s *Families) sendInvite(ctx context.Context, who Person, email string) {
	if s.mailer == nil {
		return
	}
	from := who.Email
	if from == "" {
		from = "Someone"
	}
	subject := fmt.Sprintf("%s invited you to join their family", from)
	text := fmt.Sprintf(
		"%s invited you to join their family on Family.\n\n"+
			"Accept or decline it here: %s/",
		from, familyURL,
	)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mailTimeout)
	defer cancel()
	if err := s.mailer.MailToAddress(ctx, email, subject, text); err != nil {
		s.logger.WarnContext(ctx, "invite email was not sent",
			slog.String("email", email), slog.Any("error", err))
	}
}

// Withdraw takes back an invite to the family of who.
func (s *Families) Withdraw(ctx context.Context, who Person, id uuid.UUID) error {
	return s.repo.Withdraw(ctx, who.ID, id)
}

// Accept moves who to the family that invited them.
func (s *Families) Accept(ctx context.Context, who Person, id uuid.UUID) error {
	return s.repo.Accept(ctx, who.ID, normal(who.Email), id)
}

// Decline removes an invite to who.
func (s *Families) Decline(ctx context.Context, who Person, id uuid.UUID) error {
	return s.repo.Decline(ctx, normal(who.Email), id)
}

// Leave takes who out of the family they share with others.
func (s *Families) Leave(ctx context.Context, who Person) error {
	return s.repo.Leave(ctx, who.ID)
}

func normal(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
