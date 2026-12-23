package mcptools

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
)

func TestAgentGateRefusesACallerWithoutAUser(t *testing.T) {
	err := agentGate("books", RequireAppWrite)(context.Background())

	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
}
