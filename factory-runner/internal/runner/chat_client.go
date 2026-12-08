package runner

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const (
	// chatReadLimit is the largest frame the server may send: a person's message.
	chatReadLimit = 1 << 20
	chatDialWait  = 15 * time.Second
	chatWriteWait = 10 * time.Second
)

type endChatResponse struct {
	KeepWorktree bool `json:"keepWorktree"`
}

type stoppedChatsRequest struct {
	ChatIDs []string `json:"chatIds"`
}

type stoppedChatsResponse struct {
	Chats []StoppedChat `json:"chats"`
}

// ListStoppedChats implements ChatAPI.
func (c *Client) ListStoppedChats(
	ctx context.Context,
	token string,
	chatIDs []string,
) ([]StoppedChat, error) {
	var resp stoppedChatsResponse
	err := c.call(ctx, "ListStoppedChats", token, pairTimeout,
		stoppedChatsRequest{ChatIDs: chatIDs}, &resp)
	return resp.Chats, err
}

type endChatRequest struct {
	ChatID string `json:"chatId"`
	Report string `json:"report"`
}

// EndChat implements ChatAPI.
func (c *Client) EndChat(
	ctx context.Context,
	token, chatID, report string,
) (bool, error) {
	var resp endChatResponse
	err := c.call(ctx, "EndChat", token, pairTimeout,
		endChatRequest{ChatID: chatID, Report: report}, &resp)
	return resp.KeepWorktree, err
}

// DialChat implements ChatAPI.
func (c *Client) DialChat(
	ctx context.Context,
	token, chatID string,
	after int,
) (ChatConn, error) {
	u, err := url.Parse(c.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("the server address: %w", err)
	}
	u.Scheme = strings.Replace(u.Scheme, "http", "ws", 1)
	u.Path = strings.TrimRight(u.Path, "/") + "/factory/chats/" + url.PathEscape(chatID) +
		"/runner"
	u.RawQuery = url.Values{"after": {strconv.Itoa(after)}}.Encode()

	dialCtx, cancel := context.WithTimeout(ctx, chatDialWait)
	defer cancel()
	//nolint:exhaustruct // the other options default
	conn, resp, err := websocket.Dial(dialCtx, u.String(), &websocket.DialOptions{
		HTTPClient: c.HTTP,
		HTTPHeader: http.Header{"Authorization": {"Bearer " + token}},
	})
	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		if resp != nil {
			return nil, &DialError{Status: resp.StatusCode}
		}
		return nil, fmt.Errorf("dial the chat socket: %w", err)
	}
	conn.SetReadLimit(chatReadLimit)
	return &wsConn{conn: conn}, nil
}

type wsConn struct{ conn *websocket.Conn }

func (w *wsConn) Read(ctx context.Context) (ChatFrame, error) {
	var f ChatFrame
	err := wsjson.Read(ctx, w.conn, &f)
	return f, err //nolint:wrapcheck // the caller names it
}

func (w *wsConn) Write(ctx context.Context, u ChatUpdate) error {
	ctx, cancel := context.WithTimeout(ctx, chatWriteWait)
	defer cancel()
	return wsjson.Write(ctx, w.conn, u) //nolint:wrapcheck // the caller names it
}

func (w *wsConn) Close() { _ = w.conn.CloseNow() }
