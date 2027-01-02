//nolint:exhaustruct // test fakes use zero values
package services_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/family/api/internal/domain"
	"tools.xdoubleu.com/apps/family/api/internal/services"
)

type fakeStore struct {
	family      domain.Family
	found       bool
	sent        []domain.Invite
	received    []domain.Invite
	calls       []string
	inviteUser  string
	inviteEmail string
	inviteLimit int
	findErr     error
	ensureErr   error
	sentErr     error
	receivedErr error
	inviteErr   error
	opUser      string
	opEmail     string
	opID        uuid.UUID
	withdrawErr error
	acceptErr   error
	declineErr  error
	leaveErr    error
}

func (s *fakeStore) Find(
	_ context.Context, _ string,
) (domain.Family, bool, error) {
	s.calls = append(s.calls, "Find")
	if s.findErr != nil {
		return domain.Family{}, false, s.findErr
	}
	if !s.found {
		return domain.Family{}, false, nil
	}
	return s.family, true, nil
}

func (s *fakeStore) Ensure(_ context.Context, userID string) error {
	s.calls = append(s.calls, "Ensure")
	if s.ensureErr != nil {
		return s.ensureErr
	}
	if !s.found {
		s.family = domain.Family{
			ID:      uuid.MustParse("00000000-0000-4000-8000-000000000001"),
			Members: []string{userID},
		}
		s.found = true
	}
	return nil
}

func (s *fakeStore) Sent(
	_ context.Context, userID string,
) ([]domain.Invite, error) {
	s.calls = append(s.calls, "Sent")
	s.opUser = userID
	return s.sent, s.sentErr
}

func (s *fakeStore) Received(
	_ context.Context, email string,
) ([]domain.Invite, error) {
	s.calls = append(s.calls, "Received")
	s.opEmail = email
	return s.received, s.receivedErr
}

func (s *fakeStore) Invite(
	_ context.Context, userID, email string, limit int,
) error {
	s.calls = append(s.calls, "Invite")
	s.inviteUser, s.inviteEmail, s.inviteLimit = userID, email, limit
	return s.inviteErr
}

func (s *fakeStore) Withdraw(
	_ context.Context, userID string, id uuid.UUID,
) error {
	s.calls = append(s.calls, "Withdraw")
	s.opUser, s.opID = userID, id
	return s.withdrawErr
}

func (s *fakeStore) Accept(
	_ context.Context, userID, email string, id uuid.UUID,
) error {
	s.calls = append(s.calls, "Accept")
	s.opUser, s.opEmail, s.opID = userID, email, id
	return s.acceptErr
}

func (s *fakeStore) Decline(
	_ context.Context, email string, id uuid.UUID,
) error {
	s.calls = append(s.calls, "Decline")
	s.opEmail, s.opID = email, id
	return s.declineErr
}

func (s *fakeStore) Leave(_ context.Context, userID string) error {
	s.calls = append(s.calls, "Leave")
	s.opUser = userID
	return s.leaveErr
}

type sentMail struct {
	email   string
	subject string
	text    string
	expired time.Time
}

type recordingMailer struct {
	sent []sentMail
	err  error
}

func (m *recordingMailer) MailToAddress(
	ctx context.Context, email, subject, text string,
) error {
	deadline, _ := ctx.Deadline()
	m.sent = append(m.sent, sentMail{
		email: email, subject: subject, text: text, expired: deadline,
	})
	return m.err
}

func newFamilies(store *fakeStore, mailer services.Mailer) *services.Families {
	return services.New(store, mailer, slog.New(slog.DiscardHandler))
}

func TestOfEnsuresAFamilyAndReturnsErrors(t *testing.T) {
	ctx := context.Background()
	store := &fakeStore{}
	s := newFamilies(store, nil)
	family, err := s.Of(ctx, "u1")
	require.NoError(t, err)
	assert.Equal(t, []string{"u1"}, family.Members)
	assert.Equal(t, []string{"Find", "Ensure", "Find"}, store.calls)

	store2 := &fakeStore{found: true, family: domain.Family{
		ID:      uuid.MustParse("00000000-0000-4000-8000-000000000002"),
		Members: []string{"u2"},
	}}
	got, err := newFamilies(store2, nil).Of(ctx, "u2")
	require.NoError(t, err)
	assert.Equal(t, store2.family, got)
	assert.Equal(t, []string{"Find"}, store2.calls)

	boom := errors.New("boom")
	_, err = newFamilies(&fakeStore{findErr: boom}, nil).Of(ctx, "u1")
	require.ErrorIs(t, err, boom)
	_, err = newFamilies(&fakeStore{ensureErr: boom}, nil).Of(ctx, "u1")
	require.ErrorIs(t, err, boom)
}

func TestOverviewFiltersAndNormalises(t *testing.T) {
	ctx := context.Background()
	me, other, stranger := "u1", "u2", "u3"
	store := &fakeStore{
		found: true,
		family: domain.Family{
			ID:      uuid.MustParse("00000000-0000-4000-8000-000000000001"),
			Members: []string{me, other},
		},
		sent: []domain.Invite{{ID: uuid.New(), FromUserID: me, Email: "a@b.c"}},
		received: []domain.Invite{
			{ID: uuid.New(), FromUserID: other, Email: "me@example.com"},
			{ID: uuid.New(), FromUserID: stranger, Email: "me@example.com"},
		},
	}
	s := newFamilies(store, nil)
	got, err := s.Overview(ctx, services.Person{ID: me, Email: " Me@Example.com "})
	require.NoError(t, err)
	assert.Equal(t, []string{me, other}, got.Members)
	assert.Equal(t, store.sent, got.Sent)
	require.Len(t, got.Received, 1)
	assert.Equal(t, stranger, got.Received[0].FromUserID)
	assert.Equal(t, "me@example.com", store.opEmail)

	store2 := &fakeStore{found: true, family: domain.Family{
		ID: uuid.New(), Members: []string{me},
	}}
	got, err = newFamilies(store2, nil).Overview(
		ctx, services.Person{ID: me, Email: ""},
	)
	require.NoError(t, err)
	assert.Empty(t, got.Received)
	assert.NotContains(t, store2.calls, "Received")

	boom := errors.New("boom")
	store3 := &fakeStore{found: true, sentErr: boom}
	_, err = newFamilies(store3, nil).Overview(ctx, services.Person{ID: me})
	require.ErrorIs(t, err, boom)
	store4 := &fakeStore{
		found: true, sent: []domain.Invite{},
		received: []domain.Invite{}, receivedErr: boom,
	}
	_, err = newFamilies(store4, nil).Overview(
		ctx, services.Person{ID: me, Email: "me@example.com"},
	)
	require.ErrorIs(t, err, boom)
}

func TestInviteValidationAndNormalisation(t *testing.T) {
	ctx := context.Background()
	who := services.Person{ID: "u1", Email: "me@example.com"}
	for _, email := range []string{
		"", "nobody", "me@example.com", " ME@EXAMPLE.COM ",
		"Bob <bob@example.com>", "a@example.com, b@example.com",
	} {
		store := &fakeStore{}
		mail := &recordingMailer{}
		err := newFamilies(store, mail).Invite(ctx, who, email)
		require.ErrorIs(t, err, domain.ErrEmail, email)
		assert.NotContains(t, store.calls, "Invite", email)
		assert.Empty(t, mail.sent, email)
	}

	store := &fakeStore{}
	mail := &recordingMailer{}
	err := newFamilies(store, mail).Invite(
		ctx, who, " Friend@Example.com ",
	)
	require.NoError(t, err)
	assert.Equal(t, []string{"Invite"}, store.calls)
	assert.Equal(t, "u1", store.inviteUser)
	assert.Equal(t, "friend@example.com", store.inviteEmail)
	assert.Equal(t, 20, store.inviteLimit)
	require.Len(t, mail.sent, 1)
	assert.Equal(t, "friend@example.com", mail.sent[0].email)
	assert.Equal(t, "me@example.com invited you to join their family",
		mail.sent[0].subject)
	assert.Contains(t, mail.sent[0].text, "https://family.xdoubleu.com/")
	assert.False(t, mail.sent[0].expired.IsZero())

	// Without a verified own address the sender is shown as Someone.
	mail2 := &recordingMailer{}
	require.NoError(t, newFamilies(store, mail2).Invite(
		ctx, services.Person{ID: "u1", Email: ""}, "x@example.com",
	))
	require.Len(t, mail2.sent, 1)
	assert.Contains(t, mail2.sent[0].subject, "Someone invited you")

	// A mail that fails still leaves the stored invite.
	mail.err = assert.AnError
	require.NoError(t, newFamilies(store, mail).Invite(
		ctx, who, "another@example.com",
	))
	require.NoError(t, newFamilies(store, nil).Invite(
		ctx, who, "another@example.com",
	))

	boom := errors.New("boom")
	storeErr := &fakeStore{inviteErr: boom}
	err = newFamilies(storeErr, mail).Invite(ctx, who, "x@example.com")
	require.ErrorIs(t, err, boom)
}

func TestDelegatedOperations(t *testing.T) {
	ctx := context.Background()
	who := services.Person{ID: "u1", Email: " Me@Example.com "}
	id := uuid.New()
	store := &fakeStore{}
	s := newFamilies(store, nil)

	require.NoError(t, s.Withdraw(ctx, who, id))
	assert.Equal(t, "u1", store.opUser)
	assert.Equal(t, id, store.opID)

	require.NoError(t, s.Accept(ctx, who, id))
	assert.Equal(t, "u1", store.opUser)
	assert.Equal(t, "me@example.com", store.opEmail)
	assert.Equal(t, id, store.opID)

	require.NoError(t, s.Decline(ctx, who, id))
	assert.Equal(t, "me@example.com", store.opEmail)
	assert.Equal(t, id, store.opID)

	require.NoError(t, s.Leave(ctx, who))
	assert.Equal(t, "u1", store.opUser)

	boom := errors.New("boom")
	require.ErrorIs(t, newFamilies(&fakeStore{withdrawErr: boom}, nil).
		Withdraw(ctx, who, id), boom)
	require.ErrorIs(t, newFamilies(&fakeStore{acceptErr: boom}, nil).
		Accept(ctx, who, id), boom)
	require.ErrorIs(t, newFamilies(&fakeStore{declineErr: boom}, nil).
		Decline(ctx, who, id), boom)
	require.ErrorIs(t, newFamilies(&fakeStore{leaveErr: boom}, nil).
		Leave(ctx, who), boom)
}
