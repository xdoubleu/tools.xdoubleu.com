# Wardkeep

A task board that runs coding agents on your Mac and opens the pull requests.
One app, one binary: no server, no account, nothing hosted. Your Mac is the whole
product.

You go from download to a first opened pull request in about ten minutes.

## You need

- An Apple-silicon Mac on macOS 26 with the [`container`](https://github.com/apple/container) CLI installed (it runs each job in its own VM).
- The GitHub CLI, signed in: `gh auth login`. Wardkeep pushes and opens pull requests with that login; the job's VM never sees the token.
- A Claude setup token from `claude setup-token`.
- A GitHub repo you can push branches to.

## Install (2 minutes)

```sh
tar -xzf wardkeep-darwin-arm64.tar.gz
xattr -d com.apple.quarantine wardkeep   # the build is unsigned
sudo mv wardkeep /usr/local/bin/
container system start
wardkeep install
```

`wardkeep install` registers a LaunchAgent, so the app starts at login and
restarts if it stops. Its log is `~/Library/Logs/wardkeep.log`. To run it in the
foreground instead, run `wardkeep`.

## Set up (3 minutes)

1. Create `~/Library/Application Support/wardkeep/config.json`:

   ```json
   { "mode": "claude" }
   ```

   This is the one config file; every field is optional (`addr`, `dataDir`,
   `model`, `image`, `mcp`). Without `mode`, the board runs and no jobs do.
   Then restart: `launchctl kickstart -k gui/$(id -u)/com.xdoubleu.wardkeep`.

2. Open <http://127.0.0.1:7878/settings> and paste the Claude setup token. It is
   kept in your login Keychain, under `com.xdoubleu.tools.wardkeep`.

3. Optional: sign in MCP servers on the same page; every sign-in lives in the
   same Keychain namespace.

## Your first pull request (5 minutes)

1. Open <http://127.0.0.1:7878>, add your repo (owner, name, default branch) and
   turn on auto-pickup. Adding a repo approves it for jobs.
2. Create a task with a small, concrete title and body, for example "Add a
   CONTRIBUTING.md".
3. Move it to **Ready**. The app claims it, runs the agent in a VM, pushes the
   branch with your `gh` login and opens the pull request. The task shows the
   link and waits on it.

The first job pulls the job image, which takes a few minutes. If `gh` is not
signed in, the job ends in **Needs you** with its work kept in
`~/Library/Application Support/wardkeep/jobs/`.

Optional: enter a GitHub App on the Settings page for per-job scoped tokens and
for moving tasks on a merge. Without one, merged pull requests are not tracked.

## What it won't do

- Run on Intel Macs, Linux or Windows.
- Reach you from elsewhere: the board listens on `127.0.0.1` only. A relay for a
  phone is opt-in (`relay` in the config).
- Come with a signed or notarized build, a menu-bar icon, self-update or a
  Homebrew formula. Replace the binary by hand to update.
- Sync with, or need, a hosted board or a tools.xdoubleu.com account.
- Watch CI or merge for you, unless you enter a GitHub App.
- Run jobs while the Mac is asleep or logged out. Routines missed meanwhile run
  once on wake.
- Give the agent your GitHub login, your Keychain or the board: it sees its repo
  and the egress its proxy allows.

## Remove it

`wardkeep uninstall` stops the LaunchAgent. Delete the `wardkeep` directory under
`~/Library/Application Support` and the Keychain items under
`com.xdoubleu.tools.wardkeep` to remove everything else.
