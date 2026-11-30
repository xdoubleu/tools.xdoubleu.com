package vm

import (
	"bytes"
	"strings"
	"time"
)

const hermesBin = "hermes"

// hermesPrelude writes Hermes' config when the sandbox has a proxy: the model on a
// custom openai-compatible endpoint, the provider's proxy route, with the
// placeholder key from the environment. The model id is validated, so it is safe in
// the YAML string. HERMES_HOME is the session directory (SessionEnv).
const hermesPrelude = `if [ -n "${WARDCASE_PROXY:-}" ]; then
  mkdir -p "$HERMES_HOME" || exit 1
  printf 'model:\n  default: "%s"\n  provider: custom\n` +
	`  base_url: "%s/provider-@PROVIDER@/v1"\n' "$1" "$WARDCASE_PROXY" ` +
	`> "$HERMES_HOME/config.yaml" || exit 1
fi
`

const (
	// The prompt is read from stdin into the one argument, like OpenCode's.
	hermesStart = hermesPrelude + `exec hermes chat -Q --yolo -q "$(cat)"`
	// The session id is a parameter, never spliced into the script.
	hermesAgain = hermesPrelude + `exec hermes chat -Q --yolo --resume "$2" -q "$(cat)"`
	hermesTerm  = hermesPrelude + `shift
exec hermes chat --yolo "$@"`
	hermesACP = hermesPrelude + `exec hermes acp`
)

// Hermes runs the `hermes` CLI (Nous Research's Hermes Agent) headless on an
// openai-compatible provider. Its key is a placeholder the proxy replaces. The flags
// follow Hermes' documented `chat` options (`-q` one-shot query, `-Q` quiet output
// ending in a `session_id:` line, `--resume`) and `hermes acp`; they are checked on
// the Mac by the container test.
type Hermes struct {
	// Model is the model id sent to the provider.
	Model string
	// Provider is the proxy route of an openai-compatible provider; empty means
	// "openrouter".
	Provider string
}

func (h Hermes) script(tmpl string) string {
	return withProvider(tmpl, providerRoute(h.Provider, "openrouter"))
}

// Command implements Harness.
func (h Hermes) Command() []string {
	return []string{"sh", "-c", h.script(hermesStart), hermesBin, h.Model}
}

// Resume implements Harness.
func (h Hermes) Resume(sessionID string) []string {
	return []string{"sh", "-c", h.script(hermesAgain), hermesBin, h.Model, sessionID}
}

// ACP implements Harness: Hermes serves ACP on stdio from `hermes acp`.
func (h Hermes) ACP() []string {
	return []string{"sh", "-c", h.script(hermesACP), hermesBin, h.Model}
}

// Interactive is the argv for Hermes' terminal UI, with args passed on.
func (h Hermes) Interactive(args []string) []string {
	argv := []string{"sh", "-c", h.script(hermesTerm), hermesBin, h.Model}
	return append(argv, args...)
}

// SessionEnv implements Harness: Hermes keeps its config and sessions under
// HERMES_HOME, and its key is a placeholder the proxy replaces.
func (Hermes) SessionEnv(dir string) map[string]string {
	return map[string]string{
		"HERMES_HOME":    dir,
		"OPENAI_API_KEY": openRouterPlaceholder,
	}
}

// SessionID implements Harness: quiet mode ends with a `session_id: <id>` line.
func (Hermes) SessionID(line []byte) string {
	id, found := strings.CutPrefix(strings.TrimSpace(string(line)), "session_id:")
	if !found {
		return ""
	}
	id = strings.TrimSpace(id)
	if strings.ContainsAny(id, " \t") {
		return ""
	}
	return id
}

// LimitFrom implements Harness: Hermes prints the provider's refusal as an error
// line; only a line that says error counts, as the agent's own text may talk about
// limits. The reset is zero.
func (Hermes) LimitFrom(line []byte) (bool, time.Time) {
	lower := bytes.ToLower(line)
	if !bytes.Contains(lower, []byte("error")) && !bytes.Contains(lower, []byte("http")) {
		return false, time.Time{}
	}
	return providerLimit(string(line)), time.Time{}
}

// TransientError implements Harness.
func (Hermes) TransientError(line []byte) bool { return transportErrorLine(line) }
