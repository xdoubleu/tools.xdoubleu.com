// Package todos asks the Todos app for someone's tasks, for the apps that run
// on their own or beside it.
package todos

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"tools.xdoubleu.com/common/api/kit/httpclient"
)

const (
	askTimeout     = 10 * time.Second
	maxAnswerBytes = 1 << 20
)

var (
	// ErrNoKey is returned when this app has no key for Todos.
	ErrNoKey = errors.New("no key to ask Todos with")
	// ErrBadAnswer is returned when Todos doesn't answer as expected.
	ErrBadAnswer = errors.New("no usable answer from Todos")
	// ErrRefused is returned when Todos refuses this app or the person.
	ErrRefused = errors.New("refused by Todos")
)

// HTTPError is a refusal from Todos with its status code.
type HTTPError struct {
	StatusCode int
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("%s: status %d", ErrRefused.Error(), e.StatusCode)
}

func (e *HTTPError) Unwrap() error { return ErrRefused }

// Task is one of someone's tasks.
type Task struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	ProjectID   string `json:"projectId"`
	DueDate     string `json:"dueDate"`
	Recur       string `json:"recur"`
	Done        bool   `json:"done"`
}

// Project is one of someone's projects.
type Project struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Color  string `json:"color"`
	Locked bool   `json:"locked,omitempty"`
}

// NewTask is a task to add for someone. An ID makes a repeat add idempotent.
type NewTask struct {
	ID          string `json:"id,omitempty"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	ProjectID   string `json:"projectId,omitempty"`
	DueDate     string `json:"dueDate,omitempty"`
	Recur       string `json:"recur,omitempty"`
}

// Client asks the Todos app at address with the key this app has there.
type Client struct {
	address, key string
	http         *http.Client
}

// NewClient asks the Todos app at address, such as http://todos:8002.
func NewClient(address, key string) *Client {
	return &Client{
		address: address, key: key,
		http: httpclient.Instrument("todos", &http.Client{
			Timeout: askTimeout,
			// The key is for Todos alone.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}),
	}
}

// Configured reports whether this app has a key for Todos.
func (c *Client) Configured() bool { return c != nil && c.key != "" }

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	if c.key == "" {
		return ErrNoKey
	}
	var body io.Reader = http.NoBody
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.address+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("asking Todos: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return &HTTPError{StatusCode: res.StatusCode}
	}
	if out == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	limited := io.LimitReader(res.Body, maxAnswerBytes)
	if err = json.NewDecoder(limited).Decode(out); err != nil {
		return fmt.Errorf("%w: %w", ErrBadAnswer, err)
	}
	return nil
}

func personPath(userID, rest string) string {
	return "/todos/people/" + url.PathEscape(userID) + rest
}

// ListProjects returns someone's projects.
func (c *Client) ListProjects(ctx context.Context, userID string) ([]Project, error) {
	var out []Project
	err := c.do(ctx, http.MethodGet, personPath(userID, "/projects"), nil, &out)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CreateProject adds a project for someone.
func (c *Client) CreateProject(
	ctx context.Context, userID, name string,
) (Project, error) {
	var out Project
	err := c.do(ctx, http.MethodPost, personPath(userID, "/projects"),
		map[string]string{"name": name}, &out)
	return out, err
}

// ListTasks returns someone's tasks in projectID with view "open" or "done".
func (c *Client) ListTasks(
	ctx context.Context, userID, projectID, view string,
) ([]Task, error) {
	query := url.Values{}
	if projectID != "" {
		query.Set("projectId", projectID)
	}
	if view != "" {
		query.Set("view", view)
	}
	path := personPath(userID, "/tasks")
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out []Task
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CreateTask adds a task for someone.
func (c *Client) CreateTask(
	ctx context.Context, userID string, task NewTask,
) (Task, error) {
	var out Task
	err := c.do(ctx, http.MethodPost, personPath(userID, "/tasks"), task, &out)
	return out, err
}

// DeleteTask removes a task. A task that is already gone is not an error.
func (c *Client) DeleteTask(ctx context.Context, userID, taskID string) error {
	err := c.do(ctx, http.MethodDelete,
		personPath(userID, "/tasks/"+url.PathEscape(taskID)), nil, nil)
	var statusErr *HTTPError
	if errors.As(err, &statusErr) && statusErr.StatusCode == http.StatusNotFound {
		return nil
	}
	return err
}
