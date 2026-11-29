package vm_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHermesHoldsOnlyAPlaceholderKeyAndKeepsItsStateInTheSessionDir(t *testing.T) {
	env := zeroHermes().SessionEnv("/session")
	assert.Equal(t, "/session", env["HERMES_HOME"])
	assert.Equal(t, "replaced-by-the-host-proxy", env["OPENAI_API_KEY"])
}

func TestHermesIsPointedAtItsProviderRouteAndModel(t *testing.T) {
	h := zeroHermes()
	cmd := h.Command()
	assert.Contains(t, cmd[2], "provider-openrouter/v1")
	assert.Contains(t, cmd[2], "hermes chat -Q --yolo -q")
	assert.Equal(t, "a/b", cmd[4])
	assert.Contains(t, h.ACP()[2], "exec hermes acp")
	resume := h.Resume("s1")
	assert.Contains(t, resume[2], `--resume "$2"`)
	assert.Equal(t, []string{"a/b", "s1"}, resume[4:])
	term := h.Interactive([]string{"-x"})
	assert.Equal(t, "-x", term[len(term)-1])
}

func TestHermesProviderRouteFollowsTheProvider(t *testing.T) {
	h := zeroHermes()
	h.Provider = "my-llm"
	assert.Contains(t, h.Command()[2], "provider-my-llm/v1")
	h.Provider = "bad;name"
	assert.Contains(t, h.Command()[2], "provider-openrouter/v1")
}

func TestHermesReadsTheSessionFromTheSessionIDLine(t *testing.T) {
	h := zeroHermes()
	assert.Equal(t, "20260101_abc", h.SessionID([]byte("session_id: 20260101_abc\n")))
	assert.Empty(t, h.SessionID([]byte("the session_id: is shown")))
	assert.Empty(t, h.SessionID([]byte("session_id: two words")))
	assert.Empty(t, h.SessionID([]byte("hello")))
}

func TestHermesProviderRefusalsAreALimit(t *testing.T) {
	h := zeroHermes()
	limited, at := h.LimitFrom([]byte(`Error: HTTP 402: insufficient credits`))
	assert.True(t, limited)
	assert.True(t, at.IsZero())
	for _, line := range []string{
		"the rate limit handling is done", "Error: file not found", "all good",
	} {
		limited, _ = h.LimitFrom([]byte(line))
		assert.False(t, limited, line)
	}
}

func TestHermesTransportFailuresAreTransient(t *testing.T) {
	h := zeroHermes()
	assert.True(t, h.TransientError([]byte(`{"error":"fetch failed"}`)))
	assert.False(t, h.TransientError([]byte(`ok`)))
}
