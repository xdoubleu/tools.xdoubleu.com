package services

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/mailer"
)

const (
	// listWithin keeps the page quick when Slack is slow.
	listWithin = 3 * time.Second
	// sendWithin is all tries together: the server itself answers in 10 seconds.
	sendWithin = 8 * time.Second
)

// Channels keeps which topic goes to which channel.
type Channels interface {
	// Chosen returns the ID of the channel of each topic that has one.
	Chosen(ctx context.Context) (map[domain.Topic]string, error)
	Choose(ctx context.Context, topic domain.Topic, channel, by string) error
}

// Slack is our own Slack app.
type Slack interface {
	// Channels are the ones it was invited to.
	Channels(ctx context.Context) ([]domain.Channel, error)
	// Post returns domain.ErrNotInvited for a channel it isn't in, or not any more.
	Post(ctx context.Context, to domain.Thread, text string) (domain.Thread, error)
}

// Mailer sends mail.
type Mailer interface {
	SendTo(ctx context.Context, to, subject, body string) error
}

// Notifications sends the messages of the apps, to Slack and by mail. Whoever
// sends hears whether it worked; nothing is kept to try again later.
type Notifications struct {
	channels Channels
	slack    Slack
	mail     Mailer
	people   People
	logger   *slog.Logger
}

// NewNotifications returns the rules on what they need. slack is nil when it has
// not been set up.
func NewNotifications(
	channels Channels, slack Slack, mail Mailer, people People, logger *slog.Logger,
) *Notifications {
	return &Notifications{
		channels: channels, slack: slack, mail: mail, people: people, logger: logger,
	}
}

// Send posts text for app in the channel of the topic, under the message thread
// when that is still in the same channel. It returns the thread to answer in.
func (n *Notifications) Send(
	ctx context.Context, app, name, text, thread string,
) (string, error) {
	topic, err := domain.TopicOf(name)
	if err != nil {
		return "", err
	}
	if !access.MaySend(app, name) {
		return "", domain.ErrMaySend
	}
	if n.slack == nil {
		return "", domain.ErrNotSetUp
	}
	chosen, err := n.channels.Chosen(ctx)
	if err != nil {
		return "", err
	}
	channel, ok := chosen[topic]
	if !ok {
		return "", domain.ErrNoChannel
	}
	posted, err := n.post(ctx, domain.ThreadIn(channel, thread), text)
	if err != nil {
		return "", err
	}
	return posted.String(), nil
}

func (n *Notifications) post(
	ctx context.Context, to domain.Thread, text string,
) (domain.Thread, error) {
	ctx, cancel := context.WithTimeout(ctx, sendWithin)
	defer cancel()
	posted, err := n.slack.Post(ctx, to, text)
	return posted, n.said(ctx, "Slack", err)
}

// said logs what went wrong, and tells the asker no more than they need.
func (n *Notifications) said(ctx context.Context, who string, err error) error {
	if err == nil || errors.Is(err, domain.ErrNotInvited) {
		return err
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

// Choice is what the page shows: which topic goes where, and what is possible.
type Choice struct {
	// SetUp is whether there is a Slack app at all.
	SetUp bool
	// Chosen holds the channel of each topic that has one.
	Chosen map[domain.Topic]string
	// Channels are those the app was invited to. Empty when Slack doesn't answer.
	Channels []domain.Channel
}

// Choice returns what was chosen, and between what.
func (n *Notifications) Choice(ctx context.Context) (Choice, error) {
	chosen, err := n.channels.Chosen(ctx)
	if err != nil || n.slack == nil {
		return Choice{SetUp: false, Chosen: chosen, Channels: nil}, err
	}
	listing, cancel := context.WithTimeout(ctx, listWithin)
	defer cancel()
	channels, err := n.slack.Channels(listing)
	if err != nil {
		n.logger.WarnContext(ctx, "could not list the channels",
			slog.Any("error", err))
	}
	return Choice{SetUp: true, Chosen: chosen, Channels: channels}, nil
}

// Choose sends topic to channel from now on. A test message goes there first, and
// only when that arrives does the choice count.
func (n *Notifications) Choose(
	ctx context.Context, name, channel, by string,
) error {
	topic, err := domain.TopicOf(name)
	if err != nil {
		return err
	}
	if n.slack == nil {
		return domain.ErrNotSetUp
	}
	to := domain.Thread{Channel: channel, Message: ""}
	if _, err = n.post(ctx, to, About(topic)+" arrive here from now on."); err != nil {
		return err
	}
	if err = n.channels.Choose(ctx, topic, channel, by); err != nil {
		return err
	}
	n.logger.InfoContext(ctx, "channel chosen",
		slog.String("topic", name), slog.String("by", by))
	return nil
}

// About says what a topic is.
func About(topic domain.Topic) string {
	if topic == domain.Agents {
		return "Messages from the factory and its agents"
	}
	return "Messages from the apps"
}
