package feeds_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	feedsv1 "tools.xdoubleu.com/gen/feeds/v1"
)

// TestEmailInbound_ValidSignature_IngestsItem covers the full happy path.
func TestEmailInbound_ValidSignature_IngestsItem(t *testing.T) {
	mux := feedstest.GetRoutes()
	feedID, token, client := feedstest.CreateEmailFeedFor(t, mux)
	stub := feedstest.NewResendReceivingStub(t)
	stub.HTML = "<p>Fresh newsletter content</p>"

	to := token + "@mail.example.com"
	body := feedstest.InboundPayload(to, "This week's issue", "email-1")
	headers := feedstest.SignEmailWebhookBody(
		t,
		feedstest.EmailWebhookSecret(),
		"msg-1",
		body,
	)

	rec := feedstest.PostWebhook(mux, body, headers)
	assert.Equal(t, http.StatusOK, rec.Code)

	sourceURL := "mailto:" + feedID + "/" + feedstest.MessageIDFor("email-1")
	item := feedstest.ItemBySourceURL(t, client, sourceURL)
	require.NotNil(t, item)
	assert.Equal(t, "This week's issue", item.Title)
	assert.True(t, item.HasContent)
	assert.Contains(
		t, feedstest.FetchItemContent(t, client, item.Id), "Fresh newsletter content",
	)
}

// TestEmailInbound_BlankSubject_DefaultsTitle: a blank subject gets the
// default title.
func TestEmailInbound_BlankSubject_DefaultsTitle(t *testing.T) {
	mux := feedstest.GetRoutes()
	feedID, token, client := feedstest.CreateEmailFeedFor(t, mux)
	feedstest.NewResendReceivingStub(t)

	to := token + "@mail.example.com"
	body := feedstest.InboundPayload(to, "   ", "email-blank-subject")
	headers := feedstest.SignEmailWebhookBody(
		t,
		feedstest.EmailWebhookSecret(),
		"msg-blank",
		body,
	)

	rec := feedstest.PostWebhook(mux, body, headers)
	assert.Equal(t, http.StatusOK, rec.Code)

	sourceURL := "mailto:" + feedID + "/" + feedstest.MessageIDFor(
		"email-blank-subject",
	)
	item := feedstest.ItemBySourceURL(t, client, sourceURL)
	require.NotNil(t, item)
	assert.Equal(t, "Email newsletter", item.Title)
}

func TestEmailInbound_InvalidSignature_Rejected(t *testing.T) {
	mux := feedstest.GetRoutes()
	_, token, client := feedstest.CreateEmailFeedFor(t, mux)
	feedstest.NewResendReceivingStub(t)

	to := token + "@mail.example.com"
	body := feedstest.InboundPayload(to, "Should not land", "email-2")
	headers := feedstest.SignEmailWebhookBody(
		t,
		feedstest.FakeWebhookSecret("FAKE-WRONG-SECRET-FOR-TESTS"),
		"msg-2",
		body,
	)

	rec := feedstest.PostWebhook(mux, body, headers)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Nil(t, feedstest.ItemBySourceURL(t, client, "mailto:x/email-2"))
}

func TestEmailInbound_UnknownToken_NoOp(t *testing.T) {
	mux := feedstest.GetRoutes()
	feedstest.NewResendReceivingStub(t)

	to := "not-a-real-token@mail.example.com"
	body := feedstest.InboundPayload(to, "Nobody home", "email-3")
	headers := feedstest.SignEmailWebhookBody(
		t,
		feedstest.EmailWebhookSecret(),
		"msg-3",
		body,
	)

	rec := feedstest.PostWebhook(mux, body, headers)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestEmailInbound_MalformedBody_BadRequest(t *testing.T) {
	mux := feedstest.GetRoutes()
	body := []byte("not json")
	headers := feedstest.SignEmailWebhookBody(
		t,
		feedstest.EmailWebhookSecret(),
		"msg-4",
		body,
	)

	rec := feedstest.PostWebhook(mux, body, headers)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestEmailInbound_SourceURLUniqueness(t *testing.T) {
	mux := feedstest.GetRoutes()
	feedA, tokenA, client := feedstest.CreateEmailFeedFor(t, mux)
	feedB, tokenB, _ := feedstest.CreateEmailFeedFor(t, mux)
	stub := feedstest.NewResendReceivingStub(t)
	stub.HTML = "<p>Same message id, different feeds</p>"

	for _, tok := range []string{tokenA, tokenB} {
		to := tok + "@mail.example.com"
		body := feedstest.InboundPayload(to, "Shared subject", "shared-email-id")
		headers := feedstest.SignEmailWebhookBody(
			t,
			feedstest.EmailWebhookSecret(),
			"msg-"+tok,
			body,
		)
		rec := feedstest.PostWebhook(mux, body, headers)
		require.Equal(t, http.StatusOK, rec.Code)
	}

	msgID := feedstest.MessageIDFor("shared-email-id")
	itemA := feedstest.ItemBySourceURL(t, client, "mailto:"+feedA+"/"+msgID)
	itemB := feedstest.ItemBySourceURL(t, client, "mailto:"+feedB+"/"+msgID)
	require.NotNil(t, itemA)
	require.NotNil(t, itemB)
	assert.NotEqual(t, itemA.Id, itemB.Id)
}

// TestEmailInbound_ResendFetchFails_NoOp: a failed body fetch still acks 200,
// ingests nothing, and records last_error.
func TestEmailInbound_ResendFetchFails_NoOp(t *testing.T) {
	mux := feedstest.GetRoutes()
	feedID, token, client := feedstest.CreateEmailFeedFor(t, mux)
	stub := feedstest.NewResendReceivingStub(t)
	stub.Status = http.StatusInternalServerError

	to := token + "@mail.example.com"
	body := feedstest.InboundPayload(to, "Never arrives", "email-fetchfail")
	headers := feedstest.SignEmailWebhookBody(
		t,
		feedstest.EmailWebhookSecret(),
		"msg-fetchfail",
		body,
	)

	rec := feedstest.PostWebhook(mux, body, headers)
	assert.Equal(t, http.StatusOK, rec.Code)

	assert.Nil(t, feedstest.ItemBySourceURL(
		t, client, "mailto:"+feedID+"/"+feedstest.MessageIDFor("email-fetchfail"),
	))

	list, err := client.ListFeeds(
		context.Background(), &feedsv1.ListFeedsRequest{},
	)
	require.NoError(t, err)
	var found *feedsv1.Feed
	for _, f := range list.Feeds {
		if f.Id == feedID {
			found = f
		}
	}
	require.NotNil(t, found)
	assert.Contains(t, found.LastError, "500")
}

// TestEmailInbound_Resend_KeepsDismissedItemHidden: resending the same email
// leaves a dismissed item dismissed, since the signal is history.
func TestEmailInbound_Resend_KeepsDismissedItemHidden(t *testing.T) {
	mux := feedstest.GetRoutes()
	feedID, token, client := feedstest.CreateEmailFeedFor(t, mux)
	stub := feedstest.NewResendReceivingStub(t)
	stub.HTML = "<p>Computer club newsletter</p>"

	to := token + "@mail.example.com"
	body := feedstest.InboundPayload(to, "Issue #1", "email-resend")
	headers := feedstest.SignEmailWebhookBody(
		t,
		feedstest.EmailWebhookSecret(),
		"msg-resend-1",
		body,
	)
	rec := feedstest.PostWebhook(mux, body, headers)
	require.Equal(t, http.StatusOK, rec.Code)

	sourceURL := "mailto:" + feedID + "/" + feedstest.MessageIDFor("email-resend")
	item := feedstest.ItemBySourceURL(t, client, sourceURL)
	require.NotNil(t, item)

	feedstest.DismissItemInDB(t, item.Id)

	rec = feedstest.PostWebhook(mux, body, headers)
	require.Equal(t, http.StatusOK, rec.Code)

	assert.Nil(t, feedstest.ItemBySourceURL(t, client, sourceURL))
}

func TestEmailInbound_IgnoredEventType_NoOp(t *testing.T) {
	mux := feedstest.GetRoutes()
	_, token, _ := feedstest.CreateEmailFeedFor(t, mux)

	to := token + "@mail.example.com"
	payload, _ := json.Marshal(map[string]any{
		"type": "email.bounced",
		"data": map[string]any{
			"email_id": "email-ignored",
			"to":       []string{to},
		},
	})
	headers := feedstest.SignEmailWebhookBody(
		t,
		feedstest.EmailWebhookSecret(),
		"msg-ignored",
		payload,
	)

	rec := feedstest.PostWebhook(mux, payload, headers)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestEmailInbound_MissingMessageID_FallsBackToEmailID(t *testing.T) {
	mux := feedstest.GetRoutes()
	feedID, token, client := feedstest.CreateEmailFeedFor(t, mux)
	stub := feedstest.NewResendReceivingStub(t)
	stub.HTML = "<p>No message id in payload</p>"

	to := token + "@mail.example.com"
	payload, _ := json.Marshal(map[string]any{
		"type": "email.received",
		"data": map[string]any{
			"email_id": "email-no-msgid",
			"to":       []string{to},
			"subject":  "No message id",
		},
	})
	headers := feedstest.SignEmailWebhookBody(
		t,
		feedstest.EmailWebhookSecret(),
		"msg-no-msgid",
		payload,
	)

	rec := feedstest.PostWebhook(mux, payload, headers)
	assert.Equal(t, http.StatusOK, rec.Code)

	item := feedstest.ItemBySourceURL(t, client, "mailto:"+feedID+"/email-no-msgid")
	require.NotNil(t, item)
	assert.Equal(t, "No message id", item.Title)
}

// TestEmailInbound_ReceivedForFallback_IngestsItem: "received_for" is tried.
func TestEmailInbound_ReceivedForFallback_IngestsItem(t *testing.T) {
	mux := feedstest.GetRoutes()
	feedID, token, client := feedstest.CreateEmailFeedFor(t, mux)
	stub := feedstest.NewResendReceivingStub(t)
	stub.HTML = "<p>Found via received_for</p>"

	to := token + "@mail.example.com"
	payload, _ := json.Marshal(map[string]any{
		"type": "email.received",
		"data": map[string]any{
			"email_id":     "email-received-for",
			"message_id":   feedstest.MessageIDFor("email-received-for"),
			"to":           []string{"someone-else@example.com"},
			"received_for": []string{to},
			"subject":      "Via received_for",
		},
	})
	headers := feedstest.SignEmailWebhookBody(
		t,
		feedstest.EmailWebhookSecret(),
		"msg-received-for",
		payload,
	)

	rec := feedstest.PostWebhook(mux, payload, headers)
	assert.Equal(t, http.StatusOK, rec.Code)

	item := feedstest.ItemBySourceURL(
		t, client, "mailto:"+feedID+"/"+feedstest.MessageIDFor("email-received-for"),
	)
	require.NotNil(t, item)
	assert.Equal(t, "Via received_for", item.Title)
}

// TestEmailInbound_SkipsNonMatchingToAddress: scanning continues past a
// non-matching "to" address.
func TestEmailInbound_SkipsNonMatchingToAddress(t *testing.T) {
	mux := feedstest.GetRoutes()
	feedID, token, client := feedstest.CreateEmailFeedFor(t, mux)
	stub := feedstest.NewResendReceivingStub(t)
	stub.HTML = "<p>Found on the second address</p>"

	to := token + "@mail.example.com"
	payload, _ := json.Marshal(map[string]any{
		"type": "email.received",
		"data": map[string]any{
			"email_id":   "email-multi-to",
			"message_id": feedstest.MessageIDFor("email-multi-to"),
			"to":         []string{"not-an-alias@example.com", to},
			"subject":    "Multiple recipients",
		},
	})
	headers := feedstest.SignEmailWebhookBody(
		t,
		feedstest.EmailWebhookSecret(),
		"msg-multi-to",
		payload,
	)

	rec := feedstest.PostWebhook(mux, payload, headers)
	assert.Equal(t, http.StatusOK, rec.Code)

	item := feedstest.ItemBySourceURL(
		t,
		client,
		"mailto:"+feedID+"/"+feedstest.MessageIDFor("email-multi-to"),
	)
	require.NotNil(t, item)
	assert.Equal(t, "Multiple recipients", item.Title)
}
