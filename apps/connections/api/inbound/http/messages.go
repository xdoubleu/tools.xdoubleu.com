package http

import (
	"context"
)

type mailFor struct {
	UserID string `path:"userId" format:"uuid"`
	Body   Mail
}

// Mail is a mail in plain text.
type Mail struct {
	Subject string `json:"subject" minLength:"1" maxLength:"200"`
	Text    string `json:"text"    minLength:"1" maxLength:"200000"`
}

func (h *Handler) mail(ctx context.Context, in *mailFor) (*struct{}, error) {
	err := h.notifications.Mail(
		ctx, visitor(ctx).ID, in.UserID, in.Body.Subject, in.Body.Text,
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}

// InviteMail is a mail to an address that Pocket ID knows, before the person
// has any app. Only for an app that sends mail.
type InviteMail struct {
	Email   string `json:"email"   format:"email" maxLength:"254"`
	Subject string `json:"subject"                maxLength:"200"    minLength:"1"`
	Text    string `json:"text"                   maxLength:"200000" minLength:"1"`
}

func (h *Handler) mailAddress(
	ctx context.Context, in *struct{ Body InviteMail },
) (*struct{}, error) {
	err := h.notifications.MailToAddress(
		ctx, visitor(ctx).ID, in.Body.Email, in.Body.Subject, in.Body.Text,
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}
