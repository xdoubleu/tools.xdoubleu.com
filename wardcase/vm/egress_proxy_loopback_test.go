package vm_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/vm"
)

func loopbackProxy(t *testing.T) *vm.EgressProxy {
	t.Helper()
	p, err := vm.NewEgressProxy(vm.EgressConfig{Audit: nil,
		Server: "", MCPToken: nil, Providers: nil, MCPServers: nil, Credentials: nil,
		MCPRejected: nil, Transport: nil, GoProxy: "", NPM: "", RubyGems: "", NixCache: "",
		NixSrc: "", GoVuln: "", Log: nil, FetchHosts: nil, Dial: nil,
	})
	require.NoError(t, err)
	return p
}

func TestTheLoopbackIsOnlyForTheHostsOwnProxy(t *testing.T) {
	p := loopbackProxy(t)
	_, _, err := p.Listen("127.0.0.1", 0)
	require.Error(t, err, "a VM's gateway is never the loopback")
	stop, addr, err := p.ListenLoopback()
	require.NoError(t, err)
	defer stop()
	assert.True(t, strings.HasPrefix(addr, "127.0.0.1:"))
}

func TestAProxyThatCannotBindIsAnError(t *testing.T) {
	_, _, err := loopbackProxy(t).Listen("192.0.2.1", 8118)
	require.ErrorContains(t, err, "egress proxy")
}
