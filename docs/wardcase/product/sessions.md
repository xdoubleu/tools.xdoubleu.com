# Sessions

What a wardcase session gives the person running it.

## Intent

- `wardcase <harness>` runs the harness in a fresh sandbox, interactive or headless on a prompt. Each session gets its own worktree on a new branch, so concurrent sessions never collide.
- On exit it reports what is left (uncommitted changes, unpushed commits, the open PR) and removes the worktree only when nothing is left.
- `wardcase exec` runs the host's own harness, without a sandbox, behind the same credential proxy, for the owner's interactive sessions only.
- On a usage limit a headless run can continue on the next harness, handed the git state and the conversation.
- Interactive sessions for the factory's chat run over ACP, and every permission request is allowed: the sandbox is the boundary and no one is there to ask.

## Not

- Forwarding permissions to the caller: nobody can answer in an unattended chat.
