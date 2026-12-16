package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

const (
	// heartbeatTimeout stays above the 20 s hold and under nothing the server
	// enforces, so a stuck connection ends here.
	heartbeatTimeout = 35 * time.Second
	pairTimeout      = 15 * time.Second
	maxResponseBytes = 1 << 20
)

// Client calls the server's RunnerService over the Connect protocol's JSON
// encoding, so the module needs no generated code.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	Version string
	// JobsOff reads why the job loop is off, so the board can show it; nil or ""
	// reports it running.
	JobsOff func() string

	queued    atomic.Int32
	lingering atomic.Int32
	pulls     atomic.Pointer[[]LingeringPull]
}

// NewClient returns a client for the API root server.
func NewClient(server, version string) *Client {
	return &Client{
		BaseURL:   strings.TrimRight(server, "/"),
		HTTP:      http.DefaultClient,
		Version:   version,
		JobsOff:   nil,
		queued:    atomic.Int32{},
		lingering: atomic.Int32{},
		pulls:     atomic.Pointer[[]LingeringPull]{},
	}
}

type pairRequest struct {
	Code    string `json:"code"`
	Version string `json:"version"`
}

type pairResponse struct {
	DeviceToken string `json:"deviceToken"`
	RunnerName  string `json:"runnerName"`
}

type heartbeatResponse struct {
	QueuedJobs int `json:"queuedJobs"`
	// LingeringPullRequests is how many lingering pull requests hold auto pickup.
	LingeringPullRequests int             `json:"lingeringPullRequests"`
	LingeringPulls        []LingeringPull `json:"lingeringPulls"`
}

// LingeringPull is a lingering pull request holding auto pickup and what handles
// it: "fix_job", "task_job", "routine_off" or "none".
type LingeringPull struct {
	URL     string `json:"url"`
	Number  int    `json:"number"`
	Reason  string `json:"reason"`
	Handler string `json:"handler"`
}

type heartbeatRequest struct {
	Version string `json:"version"`
	JobsOff string `json:"jobsOff,omitempty"`
}

// Pair trades a pairing code for the device token and the runner's name.
func (c *Client) Pair(ctx context.Context, code string) (string, string, error) {
	var resp pairResponse
	err := c.call(
		ctx,
		"Pair",
		"",
		pairTimeout,
		pairRequest{Code: code, Version: c.Version},
		&resp,
	)
	if err != nil {
		return "", "", err
	}
	if resp.DeviceToken == "" {
		return "", "", errors.New("server answered without a device token")
	}
	return resp.DeviceToken, resp.RunnerName, nil
}

// Heartbeat reports the runner alive. The server holds the call open for about
// 20 seconds before answering.
func (c *Client) Heartbeat(ctx context.Context, token string) error {
	var resp heartbeatResponse
	req := heartbeatRequest{
		Version: c.Version, JobsOff: "",
	}
	if c.JobsOff != nil {
		req.JobsOff = c.JobsOff()
	}
	err := c.call(ctx, "Heartbeat", token, heartbeatTimeout, req, &resp)
	if err == nil {
		n := min(max(resp.QueuedJobs, 0), math.MaxInt32)
		c.queued.Store(int32(n))
		c.lingering.Store(int32(min(max(resp.LingeringPullRequests, 0), math.MaxInt32)))
		c.pulls.Store(&resp.LingeringPulls)
	}
	return err
}

// Lingering is the count of lingering pull requests holding auto pickup the latest
// heartbeat reported.
func (c *Client) Lingering() int {
	return int(c.lingering.Load())
}

// LingeringPulls is the lingering pull requests holding auto pickup the latest
// heartbeat reported, with what handles each.
func (c *Client) LingeringPulls() []LingeringPull {
	if p := c.pulls.Load(); p != nil {
		return *p
	}
	return nil
}

// Queued is the count of waiting jobs the latest heartbeat reported.
func (c *Client) Queued() int {
	return int(c.queued.Load())
}

func (c *Client) call(
	ctx context.Context,
	method, token string,
	timeout time.Duration,
	in, out any,
) error {
	body, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("encode %s: %w", method, err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.BaseURL+"/factory.v1.RunnerService/"+method, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build %s: %w", method, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("read %s: %w", method, err)
	}
	if resp.StatusCode != http.StatusOK {
		var e Error
		if json.Unmarshal(data, &e) == nil && e.Code != "" {
			return &e
		}
		return fmt.Errorf("%s: unexpected status %d", method, resp.StatusCode)
	}
	if err = json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode %s: %w", method, err)
	}
	return nil
}
