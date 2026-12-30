package http_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	familyhttp "tools.xdoubleu.com/apps/family/api/inbound/http"
	"tools.xdoubleu.com/apps/family/api/internal/familytest"
)

func TestOnlyPeopleWithAnAppThatNeedsItGetIn(t *testing.T) {
	for groups, want := range map[string]int{
		"food":             http.StatusOK,
		"books,movies":     http.StatusOK,
		"taste":            http.StatusOK,
		"":                 http.StatusForbidden,
		"books,polls":      http.StatusForbidden,
		"family":           http.StatusForbidden,
		"family_admin":     http.StatusForbidden,
		"foods,not movies": http.StatusForbidden,
	} {
		p := someone()
		p.groups = groups
		status, _ := p.send(t, http.MethodGet, "/family", "")
		assert.Equal(t, want, status, groups)
	}
	nobody := person{id: "", email: "a@example.com", groups: "food", app: nil}
	status, _ := nobody.send(t, http.MethodGet, "/family", "")
	assert.Equal(t, http.StatusUnauthorized, status)
}

func TestSomeoneNewIsAFamilyOfOne(t *testing.T) {
	p := someone()
	assert.Equal(t, familyhttp.Overview{
		Members:  []familyhttp.Member{{ID: p.id, You: true}},
		Sent:     []familyhttp.SentInvite{},
		Received: []familyhttp.ReceivedInvite{}, CanBeInvited: true,
	}, p.sees(t))
	assert.Equal(t, familyOf(t, p), familyOf(t, p), "the ID stays")
}

func TestInviteAcceptAndLeave(t *testing.T) {
	ann, bob := someone(), someone()
	anns, bobs := familyOf(t, ann), familyOf(t, bob)

	// Written differently than in Pocket ID.
	ann.invites(t, " "+strings.ToUpper(bob.email))
	require.Len(t, ann.sees(t).Sent, 1)
	assert.Equal(t, bob.email, ann.sees(t).Sent[0].Email)
	received := bob.sees(t).Received
	require.Len(t, received, 1)
	assert.Equal(t, ann.id, received[0].FromID)
	assert.Len(t, familyOf(t, ann).Members, 1, "an invite alone shares nothing")

	bob.does(t, http.MethodPut, "/received/"+received[0].ID.String()+"/accepted")
	joined := familyOf(t, bob)
	assert.Equal(t, anns.ID, joined.ID)
	assert.Equal(t, []string{ann.id, bob.id}, joined.Members)
	assert.Equal(t, joined, familyOf(t, ann))
	assert.Empty(t, ann.sees(t).Sent)
	assert.Empty(t, bob.sees(t).Received)

	// Every app hears it on its next question.
	bob.does(t, http.MethodDelete, "/family/me")
	assert.Equal(t, []string{ann.id}, familyOf(t, ann).Members)
	assert.Equal(t, bobs, familyOf(t, bob), "back to what was Bob's alone")
}

func TestLeavingAloneKeepsTheFamily(t *testing.T) {
	p := someone()
	before := familyOf(t, p)
	p.does(t, http.MethodDelete, "/family/me")
	assert.Equal(t, before, familyOf(t, p))
}

func TestTheFamilyStaysWithWhoeverStays(t *testing.T) {
	ann, bob := someone(), someone()
	shared := familyOf(t, ann).ID
	bob.joins(t, ann)
	ann.does(t, http.MethodDelete, "/family/me")
	assert.Equal(t, shared, familyOf(t, bob).ID)
	assert.NotEqual(t, shared, familyOf(t, ann).ID)
	assert.Equal(t, []string{ann.id}, familyOf(t, ann).Members)
}

func TestJoiningAnotherFamilyLeavesTheFirst(t *testing.T) {
	ann, bob, cem := someone(), someone(), someone()
	bobs := familyOf(t, bob)
	bob.joins(t, ann)
	bob.joins(t, cem)
	assert.Equal(t, []string{ann.id}, familyOf(t, ann).Members)
	assert.Equal(t, []string{cem.id, bob.id}, familyOf(t, bob).Members)
	bob.does(t, http.MethodDelete, "/family/me")
	assert.Equal(t, bobs, familyOf(t, bob))
}

// Or someone could still join the family that Ann comes back to, or one she has
// no say in anymore.
func TestInvitesGoWithWhoeverSentThem(t *testing.T) {
	ann, bob, cem := someone(), someone(), someone()
	ann.invites(t, cem.email)
	open := cem.sees(t).Received
	require.Len(t, open, 1)
	ann.joins(t, bob)
	status, _ := cem.send(t, http.MethodPut,
		"/received/"+open[0].ID.String()+"/accepted", "")
	assert.Equal(t, http.StatusNotFound, status)

	ann.invites(t, cem.email)
	assert.Len(t, bob.sees(t).Sent, 1)
	ann.does(t, http.MethodDelete, "/family/me")
	assert.Empty(t, cem.sees(t).Received)
	assert.Empty(t, bob.sees(t).Sent)
}

func TestAnInviteIsOnlyForItsAddress(t *testing.T) {
	ann, bob, eve := someone(), someone(), someone()
	ann.invites(t, bob.email)
	id := ann.sees(t).Sent[0].ID.String()
	unverified := person{id: bob.id, email: "", groups: "food", app: nil}
	assert.Empty(t, unverified.sees(t).Received)
	assert.False(t, unverified.sees(t).CanBeInvited)

	for _, p := range []person{eve, unverified} {
		for _, tt := range [][2]string{
			{http.MethodPut, "/received/" + id + "/accepted"},
			{http.MethodDelete, "/received/" + id},
			// Taking it back is for Ann's family.
			{http.MethodDelete, "/invites/" + id},
		} {
			status, _ := p.send(t, tt[0], tt[1], "")
			assert.Equal(t, http.StatusNotFound, status, tt)
		}
		assert.Len(t, familyOf(t, p).Members, 1)
	}
	assert.Len(t, bob.sees(t).Received, 1)
}

func TestDeclineAndWithdraw(t *testing.T) {
	ann, bob, cem := someone(), someone(), someone()
	ann.invites(t, bob.email)
	bob.does(t, http.MethodDelete,
		"/received/"+bob.sees(t).Received[0].ID.String())
	assert.Empty(t, ann.sees(t).Sent)

	// Anyone in the family can take an invite back.
	bob.joins(t, ann)
	ann.invites(t, cem.email)
	bob.does(t, http.MethodDelete, "/invites/"+bob.sees(t).Sent[0].ID.String())
	assert.Empty(t, cem.sees(t).Received)
}

func TestAnInviteFromYourOwnFamily(t *testing.T) {
	ann, bob := someone(), someone()
	bob.joins(t, ann)
	ann.invites(t, bob.email)
	assert.Empty(t, bob.sees(t).Received)
	before := familyOf(t, bob)
	bob.does(t, http.MethodPut,
		"/received/"+ann.sees(t).Sent[0].ID.String()+"/accepted")
	assert.Equal(t, before, familyOf(t, bob))
}

// The answer is the same for an address with an account and one without.
func TestWhatCanBeInvited(t *testing.T) {
	p := someone()
	invite := func(email string) int {
		status, _ := p.send(t, http.MethodPost, "/invites",
			fmt.Sprintf(`{"email":%q}`, email))
		return status
	}
	refused := []string{
		"", "nobody", p.email, strings.ToUpper(p.email), "Bob <bob@example.com>",
		"a@example.com, b@example.com", strings.Repeat("a", 255) + "@example.com",
	}
	for _, email := range refused {
		assert.Equal(t, http.StatusUnprocessableEntity, invite(email), email)
	}
	for i := range 20 {
		email := fmt.Sprintf("%d@example.com", i)
		assert.Equal(t, http.StatusNoContent, invite(email))
	}
	assert.Equal(t, http.StatusNoContent, invite("1@example.com"), "again")
	assert.Equal(t, http.StatusConflict, invite("20@example.com"))
	assert.Len(t, p.sees(t).Sent, 20)
}

func TestAppsAskAboutPeopleOnly(t *testing.T) {
	status, _ := ask("not-an-id")
	assert.Equal(t, http.StatusUnprocessableEntity, status)
}

// Apps ask at the same time when someone opens the first one.
func TestAskingAtTheSameTimeMakesOneFamily(t *testing.T) {
	p := someone()
	ids := make([]uuid.UUID, 8)
	var wait sync.WaitGroup
	for i := range ids {
		wait.Go(func() { ids[i] = familyOf(t, p).ID })
	}
	wait.Wait()
	for _, id := range ids {
		assert.Equal(t, ids[0], id)
	}
}

type sentMail struct{ to, subject, text string }

type recordingMailer struct {
	sent []sentMail
	err  error
}

func (m *recordingMailer) MailToAddress(
	_ context.Context, email, subject, text string,
) error {
	m.sent = append(m.sent, sentMail{to: email, subject: subject, text: text})
	return m.err
}

func TestInviteSendsAMailThroughConnections(t *testing.T) {
	mail := &recordingMailer{sent: nil, err: nil}
	app, _ := familytest.NewWithMail(mail)
	p := someone()
	p.app = app

	p.invites(t, "Friend@Example.com")
	require.Len(t, mail.sent, 1)
	assert.Equal(t, "friend@example.com", mail.sent[0].to)
	assert.Contains(t, mail.sent[0].subject, "invited you")
	assert.Contains(t, mail.sent[0].text, "https://family.xdoubleu.com/")

	// A mail that can't be sent still leaves the invite.
	mail.err = assert.AnError
	other := someone()
	other.app = app
	other.invites(t, "another@example.com")
	require.Len(t, other.sees(t).Sent, 1)
}
