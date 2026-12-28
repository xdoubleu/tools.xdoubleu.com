package domain

import (
	"errors"
	"slices"
	"strings"
)

// What can go wrong with a message.
var (
	ErrNoTopic    = errors.New("there is no such type of message")
	ErrNoChannel  = errors.New("no channel has been chosen for this type of message")
	ErrNotInvited = errors.New("the Slack app is not in this channel, invite it there")
	ErrMaySend    = errors.New("this app may not send this")
	ErrNoMail     = errors.New("this person has no address that mail can go to")
)

// Mail is what apps.json calls sending mail.
const Mail = "mail"

// Topic is a type of Slack message. An app names a topic, never a channel.
type Topic string

// The topics. Urgent alerts aren't one: the monitoring sends those itself, so
// that they arrive when this app is down.
const (
	Agents Topic = "agents"
	Apps   Topic = "apps"
)

// Topics are all of them, in the order of the page.
func Topics() []Topic { return []Topic{Agents, Apps} }

// TopicOf returns the topic called name.
func TopicOf(name string) (Topic, error) {
	if !slices.Contains(Topics(), Topic(name)) {
		return "", ErrNoTopic
	}
	return Topic(name), nil
}

// Channel is a Slack channel.
type Channel struct{ ID, Name string }

// Thread is where a message landed, for a reply under it. Apps keep it as text.
type Thread struct{ Channel, Message string }

func (t Thread) String() string { return t.Channel + ":" + t.Message }

// ThreadIn reads what String wrote. A message in another channel than the
// current one can't be answered there: the empty thread starts a new one.
func ThreadIn(channel, text string) Thread {
	at, message, _ := strings.Cut(text, ":")
	if at != channel {
		return Thread{Channel: channel, Message: ""}
	}
	return Thread{Channel: channel, Message: message}
}

// Person is what Pocket ID knows of someone now. Someone who is disabled or gone
// has no groups and no address.
type Person struct {
	ID string
	// Email is empty as long as it has not been verified.
	Email  string
	Groups []string
}
