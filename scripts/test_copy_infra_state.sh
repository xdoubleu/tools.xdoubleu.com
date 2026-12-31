#!/usr/bin/env bash
# Exercises scripts/copy_infra_state.sh against fake buckets and checks that
# both apply workflows copy state before OpenTofu can run.
set -uo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPT="$ROOT_DIR/scripts/copy_infra_state.sh"
WORKFLOW="$ROOT_DIR/.github/workflows/main.yml"

fail=0
pass() { printf 'PASS: %s\n' "$1"; }
failn() { printf 'FAIL: %s\n' "$1"; fail=1; }

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/bin"

cat > "$WORK/bin/docker" <<'SH'
#!/usr/bin/env bash
while [ "$#" -gt 0 ]; do
  case $1 in
    -e) shift 2 ;;
    rclone/rclone:*) shift; exec "$FAKE_RCLONE" "$@" ;;
    *) shift ;;
  esac
done
exit 2
SH
cat > "$WORK/bin/fake-rclone" <<'SH'
#!/usr/bin/env bash
root=${RCLONE_CONFIG_R2_ENDPOINT:?}
printf '%s\n' "$*" >> "$FAKE_RCLONE_LOG"
bucket_path() { local p=${1#r2:}; echo "$root/${p%%/*}"; }
case $1 in
  lsf)
    b=${*: -1}
    dir=$(bucket_path "$b")
    [ -d "$dir" ] || exit 1
    (cd "$dir" && find . -type f | sed 's#^\./##' | LC_ALL=C sort)
    ;;
  copyto)
    [ -z "${FAKE_RCLONE_FAIL_COPY:-}" ] || exit 1
    [ -z "${FAKE_RCLONE_NOOP_COPY:-}" ] || exit 0
    src="" dst="" ignore=""
    for a in "$@"; do
      case $a in
        --ignore-existing) ignore=1 ;;
        -*) ;;
        r2:*) if [ -z "$src" ]; then src=$a; else dst=$a; fi ;;
      esac
    done
    s="$root/${src#r2:}" d="$root/${dst#r2:}"
    [ -f "$s" ] || exit 1
    if [ -n "$ignore" ] && [ -f "$d" ]; then exit 0; fi
    mkdir -p "$(dirname "$d")"
    cp "$s" "$d"
    ;;
  *) exit 2 ;;
esac
SH
chmod +x "$WORK/bin/docker" "$WORK/bin/fake-rclone"

setup() {
  rm -rf "$WORK/b"
  mkdir -p "$WORK/b/tools-xdoubleu-com-tfstate/infra" "$WORK/b/tools-xdoubleu-com-tfstate/pocket-id" "$WORK/b/infra-state"
  echo old-infra > "$WORK/b/tools-xdoubleu-com-tfstate/infra/terraform.tfstate"
  echo old-pocket > "$WORK/b/tools-xdoubleu-com-tfstate/pocket-id/terraform.tfstate"
}
run_script() {
  : > "$WORK/calls"
  PATH="$WORK/bin:$PATH" FAKE_RCLONE="$WORK/bin/fake-rclone" FAKE_RCLONE_LOG="$WORK/calls" \
    FAKE_RCLONE_NOOP_COPY="${FAKE_RCLONE_NOOP_COPY:-}" FAKE_RCLONE_FAIL_COPY="${FAKE_RCLONE_FAIL_COPY:-}" \
    TF_STATE_R2_ENDPOINT="$WORK/b" AWS_ACCESS_KEY_ID=${KEY-ok} AWS_SECRET_ACCESS_KEY=${SECRET-ok} \
    "$SCRIPT" >"$WORK/log" 2>&1
}
check_files() {
  [ "$(cat "$WORK/b/infra-state/infra/terraform.tfstate" 2>/dev/null)" = "$1" ] &&
    [ "$(cat "$WORK/b/infra-state/pocket-id/terraform.tfstate" 2>/dev/null)" = "$2" ]
}

setup
if run_script && check_files old-infra old-pocket; then pass "copies both objects preserving exact keys"; else failn "copies both objects preserving exact keys"; cat "$WORK/log"; fi
if grep -q -- '--ignore-existing' "$WORK/calls"; then pass "uses --ignore-existing"; else failn "uses --ignore-existing"; cat "$WORK/calls"; fi

setup
mkdir -p "$WORK/b/infra-state/infra"
echo newer > "$WORK/b/infra-state/infra/terraform.tfstate"
if run_script && check_files newer old-pocket; then pass "never overwrites existing newer state"; else failn "never overwrites existing newer state"; cat "$WORK/log"; fi

setup
rm "$WORK/b/tools-xdoubleu-com-tfstate/pocket-id/terraform.tfstate"
if run_script; then failn "missing source fails closed"; else pass "missing source fails closed"; fi

setup
if FAKE_RCLONE_NOOP_COPY=1 run_script; then failn "copy that leaves state missing fails closed"; else pass "copy that leaves state missing fails closed"; fi

setup
if KEY= run_script; then failn "missing credentials fail closed"; else pass "missing credentials fail closed"; fi

setup
mkdir -p "$WORK/b/infra-state/infra" "$WORK/b/infra-state/pocket-id"
cp "$WORK/b/tools-xdoubleu-com-tfstate/infra/terraform.tfstate" "$WORK/b/infra-state/infra/terraform.tfstate"
cp "$WORK/b/tools-xdoubleu-com-tfstate/pocket-id/terraform.tfstate" "$WORK/b/infra-state/pocket-id/terraform.tfstate"
rm -rf "$WORK/b/tools-xdoubleu-com-tfstate"
if run_script && check_files old-infra old-pocket; then pass "already-copied state works after the old bucket is gone"; else failn "already-copied state works after the old bucket is gone"; cat "$WORK/log"; fi

job_body() {
  awk -v job="$1" '
    $0 ~ "^  " job ":[[:space:]]*$" { inside = 1; next }
    inside && /^  [A-Za-z0-9_-]+:[[:space:]]*$/ { exit }
    inside { print }
  ' "$WORKFLOW"
}
copy_step() {
  awk '
    /- name: Copy OpenTofu state/ { inside = 1; print; next }
    inside && /^      - / { exit }
    inside && /^      - uses:/ { exit }
    inside { print }
  '
}
for job in infra-apply pocket-id-apply; do
  body=$(job_body "$job")
  copy_line=$(grep -n 'copy_infra_state.sh' <<<"$body" | head -1 | cut -d: -f1)
  init_line=$(grep -n 'tofu init' <<<"$body" | head -1 | cut -d: -f1)
  if [ -n "$copy_line" ] && [ -n "$init_line" ] && [ "$copy_line" -lt "$init_line" ]; then
    pass "$job copies state before tofu init"
  else
    failn "$job copies state before tofu init"
  fi
  step=$(copy_step <<<"$body")
  for secret in TF_STATE_R2_ACCESS_KEY_ID TF_STATE_R2_SECRET_ACCESS_KEY TF_STATE_R2_ENDPOINT; do
    if grep -q "secrets.$secret" <<<"$step"; then
      pass "$job copy step has $secret"
    else
      failn "$job copy step has $secret"
    fi
  done
done

exit "$fail"
