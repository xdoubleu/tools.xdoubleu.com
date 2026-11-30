package vm_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/vm"
)

func TestCodexRunsHeadlessWithThePromptOnStdin(t *testing.T) {
	start := zeroCodex().Command()
	assert.Equal(t, []string{"sh", "-c"}, start[:2])
	assert.Equal(t, "codex", start[3])
	assert.Contains(t, start[2], "exec codex \"$@\" exec --json")
	assert.Contains(t, start[2], "--dangerously-bypass-approvals-and-sandbox")
	assert.True(t, strings.HasSuffix(start[2], " -"), "the prompt is read from stdin")
	assert.Contains(t, start[2], `$WARDCASE_PROXY/provider-openai/v1`)

	again := zeroCodex().Resume("019a-thread")
	assert.Equal(t, []string{"codex", "", "019a-thread"}, again[3:])
	assert.Contains(t, again[2], `resume "$sid" -`)
	assert.NotContains(t, again[2], "019a-thread", "the session id is a parameter")
}

func TestCodexTerminalPassesArgsOnAndPointsAtTheProxy(t *testing.T) {
	argv := zeroCodex().Interactive([]string{"--version"})
	assert.Equal(t, []string{"codex", "", "--version"}, argv[3:])
	assert.Contains(t, argv[2], `$WARDCASE_PROXY/provider-openai/v1`)
}

func TestCodexHoldsOnlyAPlaceholderKey(t *testing.T) {
	env := zeroCodex().SessionEnv("/session")
	assert.Equal(t, "/session", env["CODEX_HOME"])
	assert.Equal(t, "replaced-by-the-host-proxy", env["OPENAI_API_KEY"])
	assert.Equal(t, "replaced-by-the-host-proxy", env["CODEX_API_KEY"])
}

func TestCodexReadsTheSessionFromTheThreadStartedEvent(t *testing.T) {
	h := zeroCodex()
	started := []byte(`{"type":"thread.started","thread_id":"th_1"}`)
	assert.Equal(t, "th_1", h.SessionID(started))
	assert.Empty(t, h.SessionID([]byte(`{"type":"turn.started","thread_id":"th_2"}`)))
	assert.Empty(t, h.SessionID([]byte(`{"type":"item.completed"}`)))
	assert.Empty(t, h.SessionID([]byte(`{"thread_id":`)))
}

// Modelled on Codex's JSONL `error` and `turn.failed` events; UNVERIFIED against a
// real limit hit.
func TestCodexUsageLimitAndQuotaErrorsAreALimit(t *testing.T) {
	for name, line := range map[string]string{
		"error event": `{"type":"error","message":"You've hit your usage limit."}`,
		"turn failed": `{"type":"turn.failed","error":{"message":"You exceeded your ` +
			`current quota, please check your plan and billing details."}}`,
		"code": `{"type":"error","message":"insufficient_quota"}`,
		"rate": `{"type":"error","message":"Rate limit reached for gpt-5"}`,
	} {
		limited, _ := zeroCodex().LimitFrom([]byte(line))
		assert.True(t, limited, name)
	}
}

func TestCodexLimitCarriesItsResetTimeWhenSaid(t *testing.T) {
	reset := time.Now().Add(2 * time.Hour).Unix()
	line := fmt.Sprintf(`{"type":"error","message":%q}`,
		fmt.Sprintf(`usage limit: {"resets_at":%d}`, reset))
	limited, at := zeroCodex().LimitFrom([]byte(line))
	assert.True(t, limited)
	assert.Equal(t, time.Unix(reset, 0).UTC(), at)

	_, at = zeroCodex().LimitFrom([]byte(`{"type":"error","message":"usage limit: ` +
		`{\"resets_in_seconds\":3600}"}`))
	assert.WithinDuration(t, time.Now().Add(time.Hour), at, time.Minute)
}

func TestOnlyCodexErrorEventsAreALimit(t *testing.T) {
	for name, line := range map[string]string{
		"agent text":  `{"type":"item.completed","item":{"text":"error: usage limit"}}`,
		"other error": `{"type":"error","message":"file not found"}`,
		"not json":    `error: usage limit`,
	} {
		limited, _ := zeroCodex().LimitFrom([]byte(line))
		assert.False(t, limited, name)
	}
}

func TestCodexTransportFailuresAreTransient(t *testing.T) {
	reset := []byte(`{"type":"error","message":"ECONNRESET"}`)
	assert.True(t, zeroCodex().TransientError(reset))
	assert.False(t, zeroCodex().TransientError([]byte(`{"type":"turn.started"}`)))
}

func TestTheShellStepHandsCodexItsFlagsAndTheProxyBase(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "args.txt")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '[%s]\\n' \"$a\" >> '" + out +
		"'; done\ncat >> '" + out + ".in'\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0o755))
	run := func(argv []string, proxy string) string {
		_ = os.Remove(out)
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"),
			"WARDCASE_PROXY="+proxy)
		cmd.Stdin = strings.NewReader("do it $(id)")
		b, err := cmd.CombinedOutput()
		require.NoError(t, err, string(b))
		got, err := os.ReadFile(out)
		require.NoError(t, err)
		return string(got)
	}

	got := run(zeroCodex().Command(), "http://gw:8118")
	assert.Equal(t, codexFlags("openai", "")+"[exec]\n"+
		"[--json]\n[--dangerously-bypass-approvals-and-sandbox]\n"+
		"[--skip-git-repo-check]\n[-]\n", got)

	got = run(zeroCodex().Command(), "")
	assert.True(t, strings.HasPrefix(got, "[exec]\n"), got)

	got = run(zeroCodex().Resume("th_9"), "")
	assert.Contains(t, got, "[resume]\n[th_9]\n[-]\n")

	got = run(zeroCodex().Interactive([]string{"--version"}), "http://gw:8118")
	assert.Equal(t, "[--dangerously-bypass-approvals-and-sandbox]\n"+
		codexFlags("openai", "")+"[--version]\n", got)

	got = run(vm.Codex{Model: "gpt-x", Provider: "other"}.Command(), "http://gw:8118")
	assert.True(t, strings.HasPrefix(got, codexFlags("other", "gpt-x")+"[exec]\n"), got)
	got = run(vm.Codex{Model: "gpt-x", Provider: ""}.Resume("th_9"), "")
	assert.True(t, strings.HasPrefix(got, "[-c]\n[model=\"gpt-x\"]\n[exec]\n"), got)
}

// codexFlags is what the shell step puts before Codex's own arguments when the
// sandbox has a proxy.
func codexFlags(provider, model string) string {
	out := ""
	if model != "" {
		out = "[-c]\n[model=\"" + model + "\"]\n"
	}
	return out + "[-c]\n[model_provider=\"wardcase\"]\n[-c]\n" +
		"[model_providers.wardcase={name=\"wardcase\",base_url=\"http://gw:8118/provider-" +
		provider + "/v1\",env_key=\"OPENAI_API_KEY\",wire_api=\"responses\"}]\n"
}

func TestAProviderNameThatIsNotARouteFallsBackToTheDefault(t *testing.T) {
	cmd := vm.Codex{Model: "", Provider: "x\"; rm -rf /"}.Command()
	assert.NotContains(t, cmd[2], "rm -rf")
	assert.Contains(t, cmd[2], "provider-openai")
}
