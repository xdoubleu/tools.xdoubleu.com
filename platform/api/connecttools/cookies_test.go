package connecttools_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	accessv1 "tools.xdoubleu.com/gen/access/v1"
	"tools.xdoubleu.com/gen/access/v1/accessv1connect"
	"tools.xdoubleu.com/platform/api/connecttools"
)

// probe is a ListUsers service that records what the helpers read from the
// request it serves: the only way to get a Connect server context.
type probe struct {
	accessv1connect.UnimplementedAccessServiceHandler

	cookie    string
	hasCookie bool
	header    string
}

func (p *probe) ListUsers(
	ctx context.Context, _ *accessv1.ListUsersRequest,
) (*accessv1.ListUsersResponse, error) {
	p.cookie, p.hasCookie = connecttools.RequestCookie(ctx, "accessToken")
	p.header = connecttools.RequestHeader(ctx, "Authorization")
	return &accessv1.ListUsersResponse{}, nil
}

// call sends one ListUsers with the given Cookie and Authorization headers.
func call(t *testing.T, cookie, authorization string) *probe {
	t.Helper()
	stub := accessv1connect.UnimplementedAccessServiceHandler{}
	p := &probe{
		UnimplementedAccessServiceHandler: stub,
		cookie:                            "",
		hasCookie:                         false,
		header:                            "",
	}
	server := connect.NewServer()
	accessv1connect.RegisterAccessServiceHandler(server, p)
	mux := http.NewServeMux()
	connecthttp.Mount(postMux{mux}, server)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	client := accessv1connect.NewAccessServiceClient(connect.NewClient(
		connecthttp.NewTransport(ts.Client(), ts.URL, connecthttp.WithReadMaxBytes(0)),
	))
	ctx, info := connect.NewClientContext(context.Background())
	if cookie != "" {
		info.RequestHeader().Set("Cookie", cookie)
	}
	if authorization != "" {
		info.RequestHeader().Set("Authorization", authorization)
	}
	_, err := client.ListUsers(ctx, &accessv1.ListUsersRequest{})
	require.NoError(t, err)
	return p
}

// postMux adapts a ServeMux to connecthttp.Mount's Handle method.
type postMux struct{ mux *http.ServeMux }

func (m postMux) Handle(pattern string, h http.Handler) {
	m.mux.Handle("POST "+pattern, h)
}

func TestRequestCookieAndHeaderReadTheServedRequest(t *testing.T) {
	p := call(t, "theme=dark; accessToken=abc123", "Bearer tok")

	assert.True(t, p.hasCookie)
	assert.Equal(t, "abc123", p.cookie)
	assert.Equal(t, "Bearer tok", p.header)
}

func TestRequestCookieIsAbsentWhenNotSent(t *testing.T) {
	p := call(t, "theme=dark", "")

	assert.False(t, p.hasCookie)
	assert.Empty(t, p.cookie)
	assert.Empty(t, p.header)
}

func TestRequestCookieAndHeaderOutsideAConnectCall(t *testing.T) {
	value, ok := connecttools.RequestCookie(context.Background(), "accessToken")
	assert.False(t, ok)
	assert.Empty(t, value)
	assert.Empty(t, connecttools.RequestHeader(context.Background(), "Authorization"))
}
