package services

import (
	"context"
	"log/slog"
	"slices"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/platform/api/access"
)

// ChooseChannel names the list to choose a channel from, on the app's page in
// Slack. The block it is in is the topic.
const ChooseChannel = "channel"

// Home is what someone sees on the app's own page in Slack.
type Home struct {
	// Admin is whether they may choose channels. Everybody else sees nothing more.
	Admin bool
	// Note is how the last choice went.
	Note   string
	Choice Choice
}

// HomePages shows that page.
type HomePages interface {
	// Email is the address of a full member of our own Slack that has been
	// confirmed, and empty for anyone else, such as a guest.
	Email(ctx context.Context, member string) (string, error)
	Show(ctx context.Context, member string, home Home) error
}

// Directory finds people in Pocket ID by their address.
type Directory interface {
	// ByEmail returns nobody when there is no such verified address.
	ByEmail(ctx context.Context, email string) (domain.Person, error)
}

// SlackHome lets an admin choose the channels in Slack itself. Slack only says
// which member it is. Pocket ID says each time who that is and whether they are
// an admin now, so access that was withdrawn counts here too.
type SlackHome struct {
	notifications *Notifications
	pages         HomePages
	directory     Directory
	logger        *slog.Logger
}

// NewSlackHome returns the rules on what they need.
func NewSlackHome(
	notifications *Notifications, pages HomePages, directory Directory,
	logger *slog.Logger,
) *SlackHome {
	return &SlackHome{
		notifications: notifications, pages: pages, directory: directory,
		logger: logger,
	}
}

// Opened shows member the page.
func (s *SlackHome) Opened(ctx context.Context, member string) {
	_, admin := s.admin(ctx, member)
	s.show(ctx, member, admin, "")
}

// Chosen sends topic to channel, if member may decide that.
func (s *SlackHome) Chosen(ctx context.Context, member, topic, channel string) {
	person, admin := s.admin(ctx, member)
	note := ""
	if admin {
		note = "Saved. The test message arrived."
		if err := s.notifications.Choose(ctx, topic, channel, person); err != nil {
			s.logger.WarnContext(ctx, "a choice in slack failed", slog.Any("error", err))
			note = "Nothing changed: the test message did not arrive."
		}
	}
	s.show(ctx, member, admin, note)
}

// admin returns who member is in Pocket ID, and whether they are an admin. No
// clear answer is no.
func (s *SlackHome) admin(ctx context.Context, member string) (string, bool) {
	email, err := s.pages.Email(ctx, member)
	if err != nil {
		s.logger.ErrorContext(ctx, "could not ask slack for a member",
			slog.Any("error", err))
		return "", false
	}
	if email == "" {
		return "", false
	}
	person, err := s.directory.ByEmail(ctx, email)
	if err != nil {
		s.logger.ErrorContext(ctx, "could not find a member in pocket id",
			slog.Any("error", err))
		return "", false
	}
	admins := access.Of("connections").Admins
	return person.ID, admins != "" && slices.Contains(person.Groups, admins)
}

func (s *SlackHome) show(ctx context.Context, member string, admin bool, note string) {
	home := Home{
		Admin: admin, Note: note,
		Choice: Choice{SetUp: true, Chosen: nil, Channels: nil},
	}
	if admin {
		choice, err := s.notifications.Choice(ctx)
		if err != nil {
			s.logger.ErrorContext(ctx, "could not read the channels",
				slog.Any("error", err))
			return
		}
		home.Choice = choice
	}
	if err := s.pages.Show(ctx, member, home); err != nil {
		s.logger.ErrorContext(ctx, "could not show the page in slack",
			slog.Any("error", err))
	}
}
