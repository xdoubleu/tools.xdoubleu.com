package http

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
)

// Channels adds choosing which type of message goes to which channel. Only for
// admins.
func (h *Handler) Channels(api huma.API) {
	huma.Get(api, "/slack", h.slack)
	huma.Put(api, "/slack/{topic}", h.choose)
}

// Slack is which type of message goes where, and what one can choose from.
type Slack struct {
	// Whether there is a Slack app at all.
	SetUp  bool    `json:"setUp"`
	Topics []Topic `json:"topics" nullable:"false"`
	// Where the app was invited. Empty when Slack doesn't answer.
	Channels []Channel `json:"channels" nullable:"false"`
}

// Topic is a type of message, and the ID of the channel it goes to.
type Topic struct {
	Topic   string `json:"topic"`
	Channel string `json:"channel,omitempty"`
}

// Channel is a channel in Slack.
type Channel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type slack struct{ Body Slack }

func (h *Handler) slack(ctx context.Context, _ *struct{}) (*slack, error) {
	choice, err := h.notifications.Choice(ctx)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	body := Slack{SetUp: choice.SetUp, Topics: []Topic{}, Channels: []Channel{}}
	for _, topic := range domain.Topics() {
		body.Topics = append(body.Topics, Topic{
			Topic: string(topic), Channel: choice.Chosen[topic],
		})
	}
	for _, channel := range choice.Channels {
		body.Channels = append(body.Channels, Channel(channel))
	}
	return &slack{Body: body}, nil
}

type chosen struct {
	Topic string `path:"topic" maxLength:"20"`
	Body  struct {
		Channel string `json:"channel" pattern:"^[CG][A-Z0-9]{1,30}$"`
	}
}

func (h *Handler) choose(ctx context.Context, in *chosen) (*struct{}, error) {
	err := h.notifications.Choose(ctx, in.Topic, in.Body.Channel, visitor(ctx).ID)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}

type messageFor struct {
	Topic string `path:"topic" maxLength:"20"`
	Body  Message
}

// Message is what an app wants to say in Slack. The text may hold Slack's own
// marks, so the app escapes what others wrote.
type Message struct {
	Text string `json:"text" minLength:"1" maxLength:"4000"`
	// What came back for an earlier message, to answer under it.
	Thread string `json:"thread,omitempty" maxLength:"100"`
}

// Sent is where the message landed.
type Sent struct {
	Thread string `json:"thread"`
}

type sent struct{ Body Sent }

func (h *Handler) message(ctx context.Context, in *messageFor) (*sent, error) {
	// The service put the app's name there, by its key.
	thread, err := h.notifications.Send(
		ctx, visitor(ctx).ID, in.Topic, in.Body.Text, in.Body.Thread,
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &sent{Body: Sent{Thread: thread}}, nil
}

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
