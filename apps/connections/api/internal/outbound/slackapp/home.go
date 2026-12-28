package slackapp

import (
	"context"
	"net/http"
	"net/url"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/apps/connections/api/internal/services"
	"tools.xdoubleu.com/kit/api/httpclient"
)

const (
	// Slack's own limits.
	maxOptions = 100
	maxLabel   = 75
)

// Email returns the confirmed address of a full member of our own Slack.
func (a *App) Email(ctx context.Context, member string) (string, error) {
	var us struct {
		Team string `json:"team_id"`
	}
	if err := a.send(ctx, "auth.test", struct{}{}, &us); err != nil {
		return "", err
	}
	var found struct {
		User struct {
			Team      string `json:"team_id"`
			Deleted   bool   `json:"deleted"`
			Bot       bool   `json:"is_bot"`
			Guest     bool   `json:"is_restricted"`
			Stranger  bool   `json:"is_stranger"`
			Confirmed bool   `json:"is_email_confirmed"`
			Profile   struct {
				Email string `json:"email"`
			} `json:"profile"`
		} `json:"user"`
	}
	query := url.Values{"user": {member}}
	err := a.ask(ctx, httpclient.NewRequest(
		http.MethodGet, address+"users.info?"+query.Encode(),
	), &found)
	if err != nil {
		return "", err
	}
	// Another workspace, in a shared channel, says itself which addresses it has.
	user := found.User
	if us.Team == "" || user.Team != us.Team || !user.Confirmed ||
		user.Deleted || user.Bot || user.Guest || user.Stranger {
		return "", nil
	}
	return user.Profile.Email, nil
}

type block map[string]any

const (
	typeKey = "type"
	textKey = "text"
)

func plain(text string) block { return block{typeKey: "plain_text", textKey: text} }

func paragraph(text string) block {
	return block{typeKey: "section", textKey: plain(text)}
}

// Show puts home on the app's page of member.
func (a *App) Show(ctx context.Context, member string, home services.Home) error {
	view := block{typeKey: "home", "blocks": blocks(home)}
	var nothing struct{}
	return a.send(ctx, "views.publish",
		block{"user_id": member, "view": view}, &nothing)
}

func blocks(home services.Home) []block {
	if !home.Admin {
		return []block{paragraph("Only admins of Connections choose where messages go.")}
	}
	shown := []block{paragraph(
		"Where messages go. A test message is sent first. Urgent alerts are not " +
			"here: the monitoring sends those itself.",
	)}
	if home.Note != "" {
		shown = append(shown, paragraph(home.Note))
	}
	if len(home.Choice.Channels) == 0 {
		return append(shown, paragraph("Invite this app to a channel first."))
	}
	for _, topic := range domain.Topics() {
		row := paragraph(services.About(topic))
		row["block_id"] = string(topic)
		row["accessory"] = list(home.Choice.Channels, home.Choice.Chosen[topic])
		shown = append(shown, row)
	}
	return shown
}

func list(channels []domain.Channel, chosen string) block {
	options := []block{}
	menu := block{
		typeKey: "static_select", "action_id": services.ChooseChannel,
		"placeholder": plain("Choose a channel"),
	}
	for _, channel := range channels[:min(len(channels), maxOptions)] {
		label := []rune("#" + channel.Name)
		option := block{
			textKey: plain(string(label[:min(len(label), maxLabel)])),
			"value": channel.ID,
		}
		options = append(options, option)
		if channel.ID == chosen {
			menu["initial_option"] = option
		}
	}
	menu["options"] = options
	return menu
}
