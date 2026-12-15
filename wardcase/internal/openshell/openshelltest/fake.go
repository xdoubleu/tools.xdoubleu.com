// Package openshelltest is an in-process OpenShell gateway for tests.
package openshelltest

import (
	"context"
	"net"
	"strings"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"tools.xdoubleu.com/wardcase/internal/openshell"
	pb "tools.xdoubleu.com/wardcase/internal/openshell/gen/openshellv1"
)

// DefaultExitCode is what an exec exits with until a test sets another.
const DefaultExitCode = 3

const bufSize = 1 << 20

// Gateway is an in-process gateway: a sandbox named "bad" fails to come up,
// "noexit" streams output without an exit, and every other one is ready on the
// second poll.
type Gateway struct {
	pb.UnimplementedOpenShellServer
	Mu sync.Mutex
	// ExitCode is what every exec exits with.
	ExitCode int32
	// Stdout is what every exec prints, "out" when nil.
	Stdout []byte
	// ExitOnly, when set, limits ExitCode to execs whose command contains it;
	// the others exit 0.
	ExitOnly string
	// Failing makes every sandbox fail to come up.
	Failing bool
	polls   map[string]int
	Created []*pb.CreateSandboxRequest
	Exec    []*pb.ExecSandboxRequest
	Deleted []string
}

func (f *Gateway) Health(
	context.Context,
	*pb.HealthRequest,
) (*pb.HealthResponse, error) {
	return &pb.HealthResponse{}, nil
}

func (f *Gateway) CreateSandbox(
	_ context.Context,
	req *pb.CreateSandboxRequest,
) (*pb.SandboxResponse, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if req.GetName() == "refused" {
		return nil, status.Error(codes.FailedPrecondition, "no")
	}
	f.Created = append(f.Created, req)
	return &pb.SandboxResponse{}, nil
}

func (f *Gateway) GetSandbox(
	_ context.Context,
	req *pb.GetSandboxRequest,
) (*pb.SandboxResponse, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.polls[req.GetName()]++
	phase := pb.SandboxPhase_SANDBOX_PHASE_PROVISIONING
	switch {
	case req.GetName() == "gone":
		return nil, status.Error(codes.NotFound, "gone")
	case f.Failing || req.GetName() == "bad":
		phase = pb.SandboxPhase_SANDBOX_PHASE_ERROR
	case req.GetName() == "never":
	case f.polls[req.GetName()] > 1:
		phase = pb.SandboxPhase_SANDBOX_PHASE_READY
	}
	return &pb.SandboxResponse{
		Sandbox: &pb.Sandbox{Status: &pb.SandboxStatus{Phase: phase}},
	}, nil
}

func (f *Gateway) ExecSandbox(
	req *pb.ExecSandboxRequest,
	stream grpc.ServerStreamingServer[pb.ExecSandboxEvent],
) error {
	f.Mu.Lock()
	f.Exec = append(f.Exec, req)
	f.Mu.Unlock()
	if req.GetSandbox() == "broken" {
		return status.Error(codes.Internal, "boom")
	}
	stdout := []byte("out")
	if f.Stdout != nil {
		stdout = f.Stdout
	}
	events := []*pb.ExecSandboxEvent{
		{Payload: &pb.ExecSandboxEvent_Stdout{
			Stdout: &pb.ExecSandboxStdout{Data: stdout},
		}},
		{Payload: &pb.ExecSandboxEvent_Stderr{
			Stderr: &pb.ExecSandboxStderr{Data: []byte("err")},
		}},
	}
	exit := f.ExitCode
	if f.ExitOnly != "" &&
		!strings.Contains(strings.Join(req.GetCommand(), " "), f.ExitOnly) {
		exit = 0
	}
	if req.GetSandbox() != "noexit" {
		events = append(events, &pb.ExecSandboxEvent{
			Payload: &pb.ExecSandboxEvent_Exit{Exit: &pb.ExecSandboxExit{ExitCode: exit}},
		})
	}
	for _, ev := range events {
		if err := stream.Send(ev); err != nil {
			return err
		}
	}
	return nil
}

func (f *Gateway) DeleteSandbox(
	_ context.Context,
	req *pb.DeleteSandboxRequest,
) (*pb.DeleteSandboxResponse, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Deleted = append(f.Deleted, req.GetName())
	return &pb.DeleteSandboxResponse{}, nil
}

// Start serves a fake gateway and returns a client for it.
func Start(t *testing.T) (*openshell.Client, *Gateway) {
	t.Helper()
	lis := bufconn.Listen(bufSize)
	srv := grpc.NewServer()
	fake := &Gateway{
		UnimplementedOpenShellServer: pb.UnimplementedOpenShellServer{}, Mu: sync.Mutex{},
		polls: map[string]int{}, ExitCode: DefaultExitCode, Failing: false,
		Created: nil, Exec: nil, Deleted: nil, Stdout: nil, ExitOnly: "",
	}
	pb.RegisterOpenShellServer(srv, fake)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///fake",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return lis.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	c := openshell.New(conn)
	t.Cleanup(func() { _ = c.Close() })
	return c, fake
}
