#!/usr/bin/env bash
# Exercises scripts/resolve_deploy_version.sh against a stubbed GitHub API and
# Kamal, and a throwaway git origin that the workspace shallow-clones the way
# actions/checkout does. Commit 2 changes the deploy config; 1-6 are linear.
set -uo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPT="$ROOT_DIR/scripts/resolve_deploy_version.sh"

fail=0
pass() { printf 'PASS: %s\n' "$1"; }
failn() { printf 'FAIL: %s\n' "$1"; fail=1; }

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
FX="$WORK/fx"
mkdir -p "$WORK/bin" "$FX"

# --- origin repo: S[1]..S[6], S[2] changes config/deploy.api.yml -----------
ORIGIN="$WORK/origin"
git init -q "$ORIGIN"
git -C "$ORIGIN" config user.email t@example.com
git -C "$ORIGIN" config user.name t
git -C "$ORIGIN" config uploadpack.allowAnySHA1InWant true
mkdir -p "$ORIGIN/config" "$ORIGIN/.kamal"
echo a > "$ORIGIN/config/deploy.api.yml"
echo s > "$ORIGIN/.kamal/secrets"
echo g > "$ORIGIN/Gemfile"
S=("")
for n in 1 2 3 4 5 6; do
  if [ "$n" = 2 ]; then echo b > "$ORIGIN/config/deploy.api.yml"; fi
  echo "$n" > "$ORIGIN/f$n"
  git -C "$ORIGIN" add -A
  git -C "$ORIGIN" commit -q -m "c$n"
  S+=("$(git -C "$ORIGIN" rev-parse HEAD)")
done

# --- stubs ------------------------------------------------------------
# gh api ENDPOINT [--jq EXPR] over the fixtures built by fx/fx_norun.
cat > "$WORK/bin/gh" <<'SH'
#!/usr/bin/env bash
[ "$1" = api ] || exit 2
ep=$2
shift 2
if [ -e "$FX/gh.fail" ]; then echo "gh: HTTP 500" >&2; exit 1; fi
if [ -e "$FX/gh.flaky" ]; then rm -f "$FX/gh.flaky"; echo "gh: Server Error (HTTP 502)" >&2; exit 1; fi
case $ep in
  repos/*/commits\?sha=main*)
    body=$(jq -R '{sha: .}' "$FX/commits.txt" | jq -s .) ;;
  repos/*/actions/workflows/main.yml/runs\?branch=main\&event=push*)
    body=$(jq -R 'split(" ") | {head_sha: .[0], id: (.[1] | tonumber)}' "$FX/runs.txt" | jq -s '{workflow_runs: .}') ;;
  repos/*/actions/runs/*/jobs\?filter=latest*)
    id=${ep#*/runs/}
    body=$(cat "$FX/jobs-${id%%/*}.json") ;;
  *) echo "unexpected endpoint: $ep" >&2; exit 2 ;;
esac
if [ "${1:-}" = --jq ]; then jq -r "$2" <<<"$body"; else echo "$body"; fi
SH

# bundle exec kamal app version -q -c config/deploy.SVC.yml: with -q Kamal
# prints the live version and a blank line.
cat > "$WORK/bin/bundle" <<'SH'
#!/usr/bin/env bash
cfg=${*: -1}
svc=${cfg#config/deploy.}
svc=${svc%.yml}
if [ -e "$FX/live-$svc.fail" ]; then echo "ERROR (Errno::ECONNREFUSED)"; exit 1; fi
if [ -e "$FX/live-$svc" ]; then cat "$FX/live-$svc"; fi
SH
# ssh deploy@IP docker ps --filter label=service=tools-xdoubleu-com-SVC ...:
# prints the live containers' labels; label-SVC (or auto-label-SVC, the
# checkout's own hash) is the hash, label-SVC.fail an unreachable host.
cat > "$WORK/bin/ssh" <<'SH'
#!/usr/bin/env bash
for a in "$@"; do case $a in label=service=*) svc=${a##*-} ;; esac; done
if [ -e "$FX/label-$svc.fail" ]; then exit 255; fi
for f in "$FX/label-$svc" "$FX/auto-label-$svc"; do
  if [ -e "$f" ]; then echo "service=x,deploy-config-hash=$(cat "$f"),role=web"; exit 0; fi
done
SH
chmod +x "$WORK/bin/gh" "$WORK/bin/bundle" "$WORK/bin/ssh"

# --- fixture builders ---------------------------------------------------
fx_reset() { rm -rf "$FX"; mkdir -p "$FX"; : > "$FX/commits.txt"; : > "$FX/runs.txt"; }

# fx IDX MIG INFRA BUILD_API [PUSH_IMAGES]: a main commit (call newest first)
# with a push run whose jobs ended as given: success|skipped|failure|cancelled,
# pending (not finished) or missing (not created yet). PUSH_IMAGES defaults to success.
fx() {
  local idx=$1 run=$((100 + $1)) push=${5:-success}
  echo "${S[$idx]}" >> "$FX/commits.txt"
  echo "${S[$idx]} $run" >> "$FX/runs.txt"
  jq -n --arg mig "$2" --arg infra "$3" --arg bapi "$4" --arg pimg "$push" '
    def job($name; $c):
      if $c == "missing" then empty
      else {name: $name,
            status: (if $c == "pending" then "in_progress" else "completed" end),
            conclusion: (if $c == "pending" then null else $c end)} end;
    {jobs: [
      {name: "changes", status: "completed", conclusion: "success"},
      job("ci-pass"; $mig),
      job("Apply Infra via OpenTofu"; $infra),
      job(if $bapi == "skipped" then "Build API Workflow" else "Build API Workflow / Build API" end; $bapi),
      job(if $pimg == "skipped" then "Push images" else "Push images / Push images" end; $pimg),
      {name: "Deploy to Hetzner via Kamal", status: "queued", conclusion: null}
    ]}' > "$FX/jobs-$run.json"
}
# fx_norun IDX: a main commit whose push run doesn't exist (yet).
fx_norun() { echo "${S[$1]}" >> "$FX/commits.txt"; }
# live SERVICE IDX|none|unreadable|mixed|noisy
live() {
  rm -f "$FX/live-$1" "$FX/live-$1.fail"
  case $2 in
    none) printf '\n' > "$FX/live-$1" ;;
    unreadable) : > "$FX/live-$1.fail" ;;
    mixed) printf '%s\n\n%s\n\n' "${S[3]}" "${S[4]}" > "$FX/live-$1" ;;
    noisy) printf '  INFO connecting\n%s\n\nabc123\n' "${S[$3]}" > "$FX/live-$1" ;;
    *) printf '%s\n\n' "${S[$2]}" > "$FX/live-$1" ;;
  esac
}

# resolve OWN_IDX ATTEMPT SERVICE...: runs the script in a shallow checkout of
# S[OWN_IDX]; sets RC, and reads results with got/errs.
resolve() {
  local own=$1 attempt=$2
  shift 2
  rm -rf "$WORK/ws"
  mkdir "$WORK/ws"
  git -C "$WORK/ws" init -q
  git -C "$WORK/ws" remote add origin "file://$ORIGIN"
  git -C "$WORK/ws" fetch -q --no-tags --depth=1 origin "${S[$own]}"
  git -C "$WORK/ws" checkout -q --detach FETCH_HEAD
  : > "$WORK/out"
  local svc
  for svc in "$@"; do
    (cd "$WORK/ws" && source "$SCRIPT" && config_hash "$svc") > "$FX/auto-label-$svc"
  done
  (cd "$WORK/ws" && PATH="$WORK/bin:$PATH" FX="$FX" KAMAL_SERVER_IP=1.2.3.4 GH_TOKEN=x GITHUB_REPOSITORY=o/r \
    GITHUB_SHA="${S[$own]}" GITHUB_RUN_ATTEMPT="$attempt" GITHUB_OUTPUT="$WORK/out" \
    GITHUB_SERVER_URL=https://github.example GH_RETRY_SLEEP=0 FORCE_DEPLOY="${FORCE:-}" \
    GITHUB_EVENT_NAME="${EVENT:-push}" "$SCRIPT" "$@") 2> "$WORK/err"
  RC=$?
}
got() { sed -n "s/^$1=//p" "$WORK/out"; }

# expect LABEL SERVICE IDX|skip: asserts a clean run resolved SERVICE as given.
expect() {
  local want=$3
  [ "$want" = skip ] || want=${S[$3]}
  if [ "$RC" = 0 ] && [ "$(got "$2")" = "$want" ]; then
    pass "$1"
  else
    failn "$1 (rc=$RC, $2=$(got "$2"), want $want; $(tr '\n' ' ' < "$WORK/err"))"
  fi
}

# --- the scenarios ---------------------------------------------------------

# 1. A lone push ships its own commit.
fx_reset
fx 6 success skipped success
live api none
resolve 6 1 api
expect "lone push: api ships its own commit" api 6

# 2. The race: an older commit's job runs last, tip is built, live is older.
fx_reset
fx 6 success skipped success
fx 5 success skipped success
fx 4 success skipped success
fx 3 success skipped success
live api 3
resolve 4 1 api
expect "burst: the older job ships the tip (api)" api 6
if grep -q "shipping ${S[6]}" "$WORK/err"; then pass "burst: the cross-deploy is logged"; else failn "burst: the cross-deploy is logged"; fi

# 3. Tip still building: ship the newest built commit; the tip's own job follows.
fx_reset
fx 6 success missing pending
fx 5 pending missing pending
fx 4 success skipped success
fx 3 success skipped success
live api 3
resolve 4 1 api
expect "tip still building: ships the newest built (api)" api 4

# 4. Tip's api build failed: its deploy would never run, so don't ship it.
fx_reset
fx 6 success skipped failure
fx 5 success skipped success
live api 4
resolve 5 1 api
expect "failed build on the tip: api falls back to the previous commit" api 5

# 5. infra-apply gates: pending, cancelled and failed keep the tip back.
for state in pending cancelled failure; do
  fx_reset
  fx 6 success "$state" success
  fx 5 success skipped success
  live api 4
  resolve 5 1 api
  expect "infra-apply $state on the tip: previous commit ships" api 5
done

# 5b. push-images gates: pending, cancelled, failed or missing push-images keeps the tip back.
for state in pending cancelled failure missing; do
  fx_reset
  fx 6 success skipped success "$state"
  fx 5 success skipped success
  live api 4
  resolve 5 1 api
  expect "push-images $state on the tip: previous commit ships" api 5
done
fx_reset
fx 6 success skipped success skipped
live api 4
resolve 5 1 api
expect "push-images skipped on the tip: the tip ships" api 6

# 6. ci-pass must have passed; no run at all is not deployable.
fx_reset
fx 6 failure skipped success
fx 5 success skipped success
live api 4
resolve 5 1 api
expect "ci-pass failed on the tip: previous commit ships" api 5
fx_reset
fx_norun 6
fx 5 success skipped success
live api 4
resolve 5 1 api
expect "no run for the tip: previous commit ships" api 5

# 7. Never replace a newer live version, nor redeploy a live one.
fx_reset
fx 6 success skipped success
fx 5 success skipped success
fx 4 success skipped success
live api 6
resolve 4 1 api
expect "tip already live: the older job skips (api)" api skip
resolve 6 1 api
expect "live == own after a cross-deploy: the tip's own job skips" api skip
resolve 4 2 api
expect "re-run of an older job never downgrades" api skip
resolve 6 2 api
expect "re-run of the live commit's own job redeploys it (api)" api 6
live api 5
resolve 6 1 api
expect "live is older than the tip: the tip's own job ships it" api 6

# 8. Each service ships the newest commit that built it.
fx_reset
fx 6 success skipped skipped
fx 5 success skipped success
fx 4 success skipped success
live api 4
resolve 4 1 api
expect "api skipped on the tip: ships the newest api build" api 5

# 9. Live version unknown or ambiguous: deploy rather than guess.
fx_reset
fx 6 success skipped success
fx 5 success skipped success
live api unreadable
resolve 5 1 api
expect "live version unreadable: ships the tip" api 6
if grep -q '::warning::' "$WORK/err"; then pass "live version unreadable: warns"; else failn "live version unreadable: warns"; fi
live api mixed
resolve 5 1 api
expect "live versions disagree: ships the tip" api 6
live api noisy 6
resolve 6 1 api
expect "log noise around the live version is ignored" api skip

# 10. Nothing deployable in the window.
fx_reset
fx 6 failure skipped success
live api none
resolve 6 1 api
expect "nothing eligible: skip" api skip

# 11. Deploy-config guard: an older job must not ship a newer config change.
fx_reset
fx 6 success skipped success
fx 5 success skipped success
fx 3 success skipped success
fx 1 success skipped success
live api none
resolve 1 1 api
if [ "$RC" = 1 ] && [ -z "$(got api)" ] \
  && grep -q "::error::api: main has ${S[6]}" "$WORK/err" \
  && grep -q "github.example/o/r/actions/runs/106" "$WORK/err"; then
  pass "config changed since this run: fails and points at the tip's run"
else
  failn "config changed since this run: fails and points at the tip's run (rc=$RC; $(cat "$WORK/err"))"
fi
resolve 3 1 api
expect "unchanged config: the cross-deploy goes ahead" api 6

# 12. GitHub failures and bad usage fail the step instead of guessing.
touch "$FX/gh.fail"
resolve 6 1 api
if [ "$RC" != 0 ] && [ ! -s "$WORK/out" ]; then pass "GitHub API failure: fails, writes nothing"; else failn "GitHub API failure: fails, writes nothing (rc=$RC)"; fi
rm -f "$FX/gh.fail"
touch "$FX/gh.flaky"
resolve 6 1 api
if [ "$RC" = 0 ] && [ -n "$(got api)" ] && [ ! -e "$FX/gh.flaky" ]; then pass "transient GitHub API failure: retried"; else failn "transient GitHub API failure: retried (rc=$RC)"; fi
resolve 6 1 web
if [ "$RC" = 2 ]; then pass "unknown service: usage error"; else failn "unknown service: usage error (rc=$RC)"; fi

# 13. Replays the incident in both finish orders: every job runs, one at a
# time, and the live version is whatever the previous job shipped.
fx_reset
fx 6 success skipped success
fx 5 success skipped success
fx 4 success skipped success
fx 3 success skipped success
for order in "4 5 6" "6 5 4" "6 4" "5 4"; do
  live api 3
  for own in $order; do
    resolve "$own" 1 api
    v=$(got api)
    if [ "$v" != skip ] && [ -n "$v" ]; then printf '%s\n\n' "$v" > "$FX/live-api"; fi
  done
  if [ "$(tr -d '\n' < "$FX/live-api")" = "${S[6]}" ]; then
    pass "jobs run as $order: production ends on the tip"
  else
    failn "jobs run as $order: ends on $(tr -d '\n' < "$FX/live-api")"
  fi
done

# 15. The live commit is redeployed when its config hash differs (a config-only
# change builds nothing, so no newer commit is deployable), not when it matches.
fx_reset
fx 6 success skipped skipped
fx 5 success skipped success
live api 5
echo stale > "$FX/label-api"
resolve 6 1 api
expect "config changed since the live deploy: the live commit is redeployed" api 5
if [ -n "$(got api_config_hash)" ]; then pass "config hash is written for the deploy step"; else failn "config hash is written for the deploy step"; fi
rm "$FX/label-api"
resolve 6 1 api
expect "live container carries the current hash: skip" api skip
: > "$FX/label-api"
resolve 6 1 api
expect "live container has no hash label: redeploys" api 5
touch "$FX/label-api.fail"
resolve 6 1 api
expect "live hash unreadable: skip, no guessing" api skip
rm -f "$FX/label-api" "$FX/label-api.fail"
echo stale > "$FX/label-api"
resolve 1 1 api
expect "job on older config than the tip never applies it over the live one" api skip

# 16. force_deploy redeploys whatever is live, even with a matching hash.
FORCE=true resolve 6 1 api
expect "force_deploy redeploys the live api" api 5
live api none
FORCE=true resolve 6 1 api
expect "force_deploy with nothing live: normal resolution" api 5

# 17. A manual dispatch from main ships its own commit, even when that commit's
# push run failed, and skips only when it and its config are already live.
fx_reset
fx 6 failure skipped failure
live api 5
EVENT=workflow_dispatch resolve 6 1 api
expect "dispatch ships its own commit" api 6
live api 6
EVENT=workflow_dispatch resolve 6 1 api
expect "dispatch when the commit and config are live: skip" api skip
EVENT=workflow_dispatch FORCE=true resolve 6 1 api
expect "dispatch with force_deploy redeploys the live commit" api 6
echo stale > "$FX/label-api"
EVENT=workflow_dispatch resolve 6 1 api
expect "dispatch redeploys when the live config differs" api 6

# 14. The job names the script reads must exist in the workflows.
names_ok=1
for pair in \
  "main.yml|name: Apply Infra via OpenTofu" \
  "main.yml|name: Build API Workflow" \
  "main.yml|name: Push images" \
  "main.yml|name: Deploy to Hetzner via Kamal" \
  "build-api.yml|name: Build API" \
  "push-images.yml|name: Push images"; do
  if ! grep -qxF "    ${pair#*|}" "$ROOT_DIR/.github/workflows/${pair%%|*}"; then
    names_ok=0
    failn "job name drifted from the script: ${pair#*|} in ${pair%%|*}"
  fi
done
grep -q '^  ci-pass:' "$ROOT_DIR/.github/workflows/main.yml" || { names_ok=0; failn "job ci-pass missing in main.yml"; }
for n in 'ci-pass' 'Apply Infra via OpenTofu' 'Build API Workflow' 'Push images'; do
  grep -qF "'$n'" "$SCRIPT" || { names_ok=0; failn "script doesn't read job name: $n"; }
done
[ "$names_ok" = 1 ] && pass "job names match the workflows"

exit "$fail"
