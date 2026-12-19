// Package openshell is a small client for the OpenShell gateway's gRPC API
// (docs/engineering/factory.md). The stubs in gen/ are generated from the gateway's protos in
// proto/ (pinned at the gateway release the runner installs): `buf generate`.
package openshell

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/types/known/durationpb"

	"tools.xdoubleu.com/wardcase/internal/openshell/gen/datamodelv1"
	pb "tools.xdoubleu.com/wardcase/internal/openshell/gen/openshellv1"
)

// DefaultEndpoint is where the runner's gateway listens.
const DefaultEndpoint = "localhost:17670"

// Workspace is the gateway's default workspace.
const Workspace = "default"

// Client talks to one gateway.
type Client struct {
	conn *grpc.ClientConn
	rpc  pb.OpenShellClient
}

// MTLSDir returns where `openshell` keeps a gateway's client certificate.
func MTLSDir(gateway string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "openshell", "gateways", gateway, "mtls"), nil
}

// Dial connects to endpoint (host:port) with the client certificate, key and CA
// (tls.crt, tls.key, ca.crt) in mtlsDir.
func Dial(endpoint, mtlsDir string) (*Client, error) {
	cert, err := tls.LoadX509KeyPair(
		filepath.Join(mtlsDir, "tls.crt"), filepath.Join(mtlsDir, "tls.key"))
	if err != nil {
		return nil, fmt.Errorf("openshell client certificate: %w", err)
	}
	caPEM, err := os.ReadFile(filepath.Join(mtlsDir, "ca.crt"))
	if err != nil {
		return nil, fmt.Errorf("openshell CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("openshell CA: no certificate")
	}
	conn, err := grpc.NewClient(endpoint, grpc.WithTransportCredentials(
		credentials.NewTLS(&tls.Config{
			Certificates: []tls.Certificate{cert},
			RootCAs:      pool,
			MinVersion:   tls.VersionTLS13,
		})))
	if err != nil {
		return nil, err
	}
	return New(conn), nil
}

// New wraps an open connection to a gateway.
func New(conn *grpc.ClientConn) *Client {
	return &Client{conn: conn, rpc: pb.NewOpenShellClient(conn)}
}

// Close drops the connection.
func (c *Client) Close() error { return c.conn.Close() }

func workspace() *datamodelv1.WorkspaceSelector {
	return &datamodelv1.WorkspaceSelector{
		Selection: &datamodelv1.WorkspaceSelector_Workspace{Workspace: Workspace},
	}
}

// Health reports the gateway's status.
func (c *Client) Health(ctx context.Context) (*pb.HealthResponse, error) {
	return c.rpc.Health(ctx, &pb.HealthRequest{})
}

// Create starts a sandbox named name and returns once it is ready.
func (c *Client) Create(
	ctx context.Context,
	name string,
	spec *pb.SandboxSpec,
) error {
	if _, err := c.rpc.CreateSandbox(ctx, &pb.CreateSandboxRequest{
		WorkspaceScope: workspace(), Name: name, Spec: spec,
	}); err != nil {
		return fmt.Errorf("create sandbox %s: %w", name, err)
	}
	return c.waitReady(ctx, name)
}

func (c *Client) waitReady(ctx context.Context, name string) error {
	for {
		sb, err := c.rpc.GetSandbox(ctx, &pb.GetSandboxRequest{
			WorkspaceScope: workspace(), Name: name,
		})
		if err != nil {
			return fmt.Errorf("get sandbox %s: %w", name, err)
		}
		phase := sb.GetSandbox().GetStatus().GetPhase()
		if phase == pb.SandboxPhase_SANDBOX_PHASE_READY {
			return nil
		}
		if failed(phase) {
			return &PhaseError{
				Name: name, Phase: phase, Reason: reason(sb.GetSandbox().GetStatus()),
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(readyPoll):
		}
	}
}

// PhaseError is a sandbox that left for a phase it will not come back from.
type PhaseError struct {
	Name   string
	Phase  pb.SandboxPhase
	Reason string
}

func (e *PhaseError) Error() string {
	msg := fmt.Sprintf("sandbox %s is %s", e.Name, e.Phase)
	if e.Reason != "" {
		msg += ": " + e.Reason
	}
	return msg
}

// IsStartError reports whether the sandbox failed to start, the one phase a
// fresh sandbox may get past.
func (e *PhaseError) IsStartError() bool {
	return e.Phase == pb.SandboxPhase_SANDBOX_PHASE_ERROR
}

// reason is the gateway's own account of a sandbox's failure, "" when it gave none.
func reason(st *pb.SandboxStatus) string {
	for _, c := range st.GetConditions() {
		if c.GetStatus() != "True" && (c.GetReason() != "" || c.GetMessage() != "") {
			return strings.TrimSpace(c.GetReason() + " " + c.GetMessage())
		}
	}
	return ""
}

// readyPoll is how often Create asks whether the sandbox is up.
const readyPoll = 250 * time.Millisecond

// failed reports a phase the sandbox will not leave for ready.
func failed(phase pb.SandboxPhase) bool {
	switch phase { //nolint:exhaustive // the rest are on the way to ready
	case pb.SandboxPhase_SANDBOX_PHASE_ERROR,
		pb.SandboxPhase_SANDBOX_PHASE_DELETING,
		pb.SandboxPhase_SANDBOX_PHASE_STOPPED,
		pb.SandboxPhase_SANDBOX_PHASE_COMPLETED:
		return true
	default:
		return false
	}
}

// ExecRequest is one command in a sandbox.
type ExecRequest struct {
	Command []string
	Workdir string
	Env     map[string]string
	Stdin   string
	Timeout time.Duration
}

// Exec runs the command, streaming its output to stdout and stderr, and returns
// its exit code. An error means it could not run at all.
func (c *Client) Exec(
	ctx context.Context,
	name string,
	req ExecRequest,
	stdout, stderr io.Writer,
) (int, error) {
	msg := &pb.ExecSandboxRequest{
		WorkspaceScope: workspace(),
		Sandbox:        name,
		Command:        req.Command,
		Workdir:        req.Workdir,
		Environment:    req.Env,
		Stdin:          []byte(req.Stdin),
	}
	if req.Timeout > 0 {
		msg.ExecutionTimeout = durationpb.New(req.Timeout)
	}
	stream, err := c.rpc.ExecSandbox(ctx, msg)
	if err != nil {
		return 0, fmt.Errorf("exec in sandbox %s: %w", name, err)
	}
	for {
		ev, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			return 0, fmt.Errorf("exec in sandbox %s: stream ended without an exit", name)
		}
		if recvErr != nil {
			return 0, fmt.Errorf("exec in sandbox %s: %w", name, recvErr)
		}
		switch p := ev.GetPayload().(type) {
		case *pb.ExecSandboxEvent_Stdout:
			_, _ = stdout.Write(p.Stdout.GetData())
		case *pb.ExecSandboxEvent_Stderr:
			_, _ = stderr.Write(p.Stderr.GetData())
		case *pb.ExecSandboxEvent_Exit:
			return int(p.Exit.GetExitCode()), nil
		}
	}
}

// Delete removes the sandbox.
func (c *Client) Delete(ctx context.Context, name string) error {
	_, err := c.rpc.DeleteSandbox(ctx, &pb.DeleteSandboxRequest{
		WorkspaceScope: workspace(), Name: name,
	})
	return err
}

// List returns the names of the workspace's sandboxes.
func (c *Client) List(ctx context.Context) ([]string, error) {
	var names []string
	token := ""
	for {
		res, err := c.rpc.ListSandboxes(ctx, &pb.ListSandboxesRequest{
			WorkspaceScope: workspace(), PageToken: token,
		})
		if err != nil {
			return nil, fmt.Errorf("list sandboxes: %w", err)
		}
		for _, sb := range res.GetSandboxes() {
			names = append(names, sb.GetMetadata().GetName())
		}
		token = res.GetNextPageToken()
		if token == "" {
			return names, nil
		}
	}
}
