package runner

import (
	"context"
	"errors"
	"net/http"
	"strconv"
)

// Frame kinds of a chat socket, as the server sends them.
const (
	frameStopped = "stopped"
	frameMessage = "user_message"
	frameAnswer  = "user_answer"
	frameState   = "state"
	// frameSwitch asks the runner to continue on another harness; its payload is
	// {"harness": "...", "model": "..."}.
	frameSwitch = "switch_request"
	// frameRepoAttached says the board attached a repo to a chat that had none; its
	// payload is {"repo_id": "...", "owner": "...", "name": "..."}.
	frameRepoAttached = "repo_attached"
	// frameHandOff says the person hands the chat off as a task: the runner commits
	// what the closed chat left to its branch and keeps the worktree. It comes
	// before the stopped frame.
	frameHandOff = "handoff"
)

// ChatFrame is one message of a chat's runner socket. An event carries its seq; a
// state frame has seq 0 and ends the replay a connection starts with.
type ChatFrame struct {
	Seq     int    `json:"seq"`
	Kind    string `json:"kind"`
	Payload string `json:"payload"`
	State   string `json:"state,omitempty"`
}

// ChatEvent is one thing the harness did, for the transcript.
type ChatEvent struct {
	Kind    string `json:"kind"`
	Payload string `json:"payload"`
}

// ChatUpdate is what the runner sends: events and, when set, the state the session
// moves to (idle, working or asking).
type ChatUpdate struct {
	State  string      `json:"state"`
	Events []ChatEvent `json:"events"`
}

// ChatConn is a chat's runner socket.
type ChatConn interface {
	Read(ctx context.Context) (ChatFrame, error)
	Write(ctx context.Context, u ChatUpdate) error
	Close()
}

// DialError is a refused socket handshake.
type DialError struct{ Status int }

func (e *DialError) Error() string {
	return "the server refused the chat socket: status " + strconv.Itoa(e.Status)
}

// ChatGone reports that the server will not take the runner on this chat's socket
// again: the token is revoked, or the chat is not this runner's.
func ChatGone(err error) bool {
	var d *DialError
	if !errors.As(err, &d) {
		return false
	}
	return d.Status == http.StatusUnauthorized || d.Status == http.StatusForbidden ||
		d.Status == http.StatusNotFound
}

// ChatAPI is the server side of chats beyond what a job has: the socket and the
// close. The real Client has it; a JobAPI without it cannot run chats.
type ChatAPI interface {
	// DialChat opens the chat's socket with the device token; the server replays
	// the person's messages after the seq first.
	DialChat(ctx context.Context, token, chatID string, after int) (ChatConn, error)
	// EndChat closes the chat: the server stops it when it still runs and keeps the
	// report, of what the session left behind. It says whether the chat's worktree
	// is to be kept, because the chat belongs to a task.
	EndChat(ctx context.Context, token, chatID, report string) (bool, error)
	// ListStoppedChats returns those of the given chats that are closed.
	ListStoppedChats(
		ctx context.Context, token string, chatIDs []string,
	) ([]StoppedChat, error)
}

// StoppedChat is a closed chat and whether its worktree is kept.
type StoppedChat struct {
	ChatID       string `json:"chatId"`
	KeepWorktree bool   `json:"keepWorktree"`
}
