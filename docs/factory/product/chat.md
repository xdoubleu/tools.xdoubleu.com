# Chat

Talking to an agent through the board.

## Intent

- A chat is an interactive agent session in the sandbox, started from the board and pinned to one runner.
- The agent can put a question to the person as a card with options and free text. The card survives a reload, and the agent waits for the answer.
- A chat ends on request or when the runner goes away; what it left (uncommitted work, unpushed commits) is reported to the person.

## Constraints

- Only chat harnesses whose terms allow serving others are used.

## Not

- Resuming a chat after a runner restart: the sandbox and its turn are gone.
