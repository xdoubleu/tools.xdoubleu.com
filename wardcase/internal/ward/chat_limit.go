package ward

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"tools.xdoubleu.com/wardcase/acp"
	"tools.xdoubleu.com/wardcase/vm"
)

// StopLimited is the stop reason Prompt returns when the harness stopped at its
// usage limit; a "limited" event precedes it.
const StopLimited = "limited"

// Limit is a usage limit the chat's harness stopped at.
type Limit struct {
	// Harness is the one that stopped.
	Harness string
	// Provider is the provider that ran out, and Message says so in words.
	Provider string
	Message  string
	// Resets is when the limit lifts, zero if unknown.
	Resets time.Time
}

// tape is the chat's conversation as the ACP stream showed it, so a pause can
// summarise it whatever the harness.
type tape struct {
	mu    sync.Mutex
	turns []turn
	agent string
}

func newTape() *tape { return &tape{mu: sync.Mutex{}, turns: nil, agent: ""} }

func (t *tape) flush() {
	if strings.TrimSpace(t.agent) != "" {
		t.turns = append(t.turns, turn{who: whoAgent, text: strings.TrimSpace(t.agent)})
	}
	t.agent = ""
}

func (t *tape) user(text string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.flush()
	t.turns = append(t.turns, turn{who: whoUser, text: text})
}

func (t *tape) agentText(text string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.agent += text
}

// pending is what the agent said since the last prompt.
func (t *tape) pending() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.agent
}

func (t *tape) conversation() conversation {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.flush()
	return conversation{turns: append([]turn(nil), t.turns...), todos: nil}
}

// Prompt sends a prompt and returns the stop reason once the turn ends; the
// updates reach ChatRequest.OnEvent meanwhile. At a usage limit it emits a
// "limited" event and returns StopLimited; Limit then says what ran out.
func (c *Chat) Prompt(ctx context.Context, text string) (string, error) {
	c.tape.user(text)
	c.mu.Lock()
	send, seeded := text, c.seed
	if seeded != "" {
		send = seeded + "\n\n" + text
	}
	c.mu.Unlock()

	reason, err := c.client.Prompt(ctx, c.id, send)
	if hit, resets := c.limitedBy(reason, err); hit {
		c.mu.Lock()
		c.seed = ""
		provider := c.r.Config.providerOf(c.harness)
		c.limit = &Limit{
			Harness: c.harness, Provider: provider, Message: LimitMessage(provider),
			Resets: resets,
		}
		c.mu.Unlock()
		c.emit(acp.Event{
			Kind: "limited", Update: nil, Tool: nil, Option: "", Resets: resets,
		})
		return StopLimited, nil
	}
	if err == nil {
		c.mu.Lock()
		c.seed = ""
		c.mu.Unlock()
	}
	return reason, err
}

// limitedBy reads a finished turn for a usage limit: the error the agent answered
// the prompt with, or, when it stopped for another reason than finishing or being
// cancelled, what it said.
func (c *Chat) limitedBy(reason string, err error) (bool, time.Time) {
	var rpc *acp.RPCError
	switch {
	case errors.As(err, &rpc):
		return vm.LimitInError(rpc.Message + " " + string(rpc.Data))
	case err != nil:
		return false, time.Time{}
	case reason == acp.StopEndTurn || reason == acp.StopCancelled:
		return false, time.Time{}
	}
	return vm.LimitInError(c.tape.pending())
}

func (c *Chat) emit(e acp.Event) {
	if c.req.OnEvent != nil {
		c.req.OnEvent(e)
	}
}

// Limit is the usage limit the last prompt stopped at, if it did.
func (c *Chat) Limit() (Limit, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.limit == nil {
		return Limit{
			Harness: "", Provider: "", Message: "", Resets: time.Time{},
		}, false
	}
	return *c.limit, true
}
