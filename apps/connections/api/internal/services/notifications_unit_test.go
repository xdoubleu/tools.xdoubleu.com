//nolint:exhaustruct // test inputs set only fields under test
package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/apps/connections/api/internal/services"
	"tools.xdoubleu.com/common/api/clients/mailer"
)

func newNotifications(
	mail *fakeMailer, people *fakePeople,
) *services.Notifications {
	return services.NewNotifications(mail, people, testLogger())
}

func TestMailToPersonWithTheApp(t *testing.T) {
	ctx := context.Background()
	people := newFakePeople()
	people.people["u1"] = domain.Person{
		ID: "u1", Email: "u1@example.com", Groups: []string{"feeds"},
	}
	people.people["noemail"] = domain.Person{
		ID: "noemail", Groups: []string{"feeds"},
	}
	people.people["nomember"] = domain.Person{
		ID: "nomember", Email: "n@example.com", Groups: []string{"polls"},
	}
	mail := &fakeMailer{}
	n := newNotifications(mail, people)

	require.ErrorIs(t, n.Mail(ctx, "games", "u1", "s", "b"),
		domain.ErrMaySend)
	require.ErrorIs(t, n.Mail(ctx, "family", "u1", "s", "b"),
		domain.ErrMaySend)
	require.NoError(t, n.Mail(ctx, "feeds", "u1", "subject", "body"))
	require.Len(t, mail.sent, 1)
	assert.Equal(t, "u1@example.com", mail.sent[0].to)
	assert.Equal(t, "subject", mail.sent[0].subject)
	assert.Equal(t, "body", mail.sent[0].body)
	assert.False(t, mail.sent[0].deadline.IsZero())

	require.ErrorIs(t, n.Mail(ctx, "feeds", "noemail", "s", "b"),
		domain.ErrNoMail)
	require.ErrorIs(t, n.Mail(ctx, "feeds", "nomember", "s", "b"),
		domain.ErrNoMail)

	people.err = errors.New("identity down")
	require.ErrorIs(t, n.Mail(ctx, "feeds", "u1", "s", "b"),
		domain.ErrUnavailable)
	people.err = nil

	mail.err = mailer.ErrNotConfigured
	require.ErrorIs(t, n.Mail(ctx, "feeds", "u1", "s", "b"),
		domain.ErrNotSetUp)
	mail.err = errors.New("server failed")
	require.ErrorIs(t, n.Mail(ctx, "feeds", "u1", "s", "b"),
		domain.ErrUnavailable)
}

func TestMailToVerifiedAddress(t *testing.T) {
	ctx := context.Background()
	people := newFakePeople()
	people.byEmail["u1@example.com"] = domain.Person{
		ID: "u1", Email: "u1@example.com",
	}
	people.byEmail["empty@example.com"] = domain.Person{ID: "u1"}
	mail := &fakeMailer{}
	n := newNotifications(mail, people)

	require.ErrorIs(t, n.MailToAddress(ctx, "games", "u1@example.com", "s", "b"),
		domain.ErrMaySend)
	require.NoError(t, n.MailToAddress(
		ctx, "family", "u1@example.com", "subject", "body",
	))
	require.Len(t, mail.sent, 1)
	assert.Equal(t, "u1@example.com", mail.sent[0].to)
	require.ErrorIs(t, n.MailToAddress(ctx, "family", "empty@example.com", "s", "b"),
		domain.ErrNoMail)

	people.byEmailErr = errors.New("identity down")
	require.ErrorIs(t, n.MailToAddress(ctx, "family", "u1@example.com", "s", "b"),
		domain.ErrUnavailable)
	people.byEmailErr = nil

	mail.err = mailer.ErrNotConfigured
	require.ErrorIs(t, n.MailToAddress(ctx, "family", "u1@example.com", "s", "b"),
		domain.ErrNotSetUp)
	mail.err = errors.New("server failed")
	require.ErrorIs(t, n.MailToAddress(ctx, "family", "u1@example.com", "s", "b"),
		domain.ErrUnavailable)
}
