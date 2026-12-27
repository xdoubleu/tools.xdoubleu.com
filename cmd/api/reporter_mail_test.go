package main

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/notifications"
)

type fakeUsers struct{ err error }

func (f fakeUsers) GetByID(_ context.Context, id string) (*domain.User, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &domain.User{
		ID: id, Email: id + "@example.com", Role: "", AppAccess: nil,
		WriteAccess: nil, PrincipalID: "", HasMFA: false, DisplayName: "",
		Program: false,
	}, nil
}

type fakeQueue struct{ to, subject, body string }

func (f *fakeQueue) EnqueueTo(to, subject, body string, _ notifications.OnResult) {
	f.to, f.subject, f.body = to, subject, body
}

func TestReporterEmailLooksTheUserUp(t *testing.T) {
	got, err := reporterEmail(fakeUsers{err: nil})(context.Background(), "u1")
	require.NoError(t, err)
	assert.Equal(t, "u1@example.com", got)

	_, err = reporterEmail(fakeUsers{err: errors.New("gone")})(context.Background(), "u1")
	require.Error(t, err)
}

func TestReporterSendQueuesTheMail(t *testing.T) {
	q := &fakeQueue{to: "", subject: "", body: ""}
	reporterSend(q)("a@b.c", "subj", "body")
	assert.Equal(t, fakeQueue{to: "a@b.c", subject: "subj", body: "body"}, *q)
	assert.NotNil(t, reporterMailOption(fakeUsers{err: nil}, q))
}
