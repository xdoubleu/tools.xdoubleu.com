package vm

import (
	"strconv"
	"strings"
)

const (
	// nixMount is where NixStore is mounted: the shared /nix of every session.
	nixMount = "/nix"
	// nixSeed is the Nix install the image keeps outside /nix, which the mount
	// hides; the first session on an empty store copies it in.
	nixSeed = "/opt/nix-seed"
	// defaultNixStoreMax is the store size above which a session collects garbage
	// when the volume's capacity is unreadable.
	defaultNixStoreMax int64 = 16 << 30
	// nixHeadroom is what the volume keeps free beyond the collection limit: room
	// for a second nixpkgs and a dev shell build. The default limit is the
	// volume's capacity less this (14 GiB of the 20 GiB volume), so the store
	// collects before a branch pinning another nixpkgs can run it out of space;
	// growing the volume is the owner's call (the hint below says how), since the
	// sparsebundle is created outside wardcase.
	nixHeadroom int64 = 6 << 30
	// nixStaleDays is how long a repo's dev shell may go unused before a cold
	// build short of space drops its cached environment and profile.
	nixStaleDays = "14"
	// kib is the unit of `df -Pk`, which macOS and Linux share.
	kib int64 = 1024
	// nixGCLog is where, under the store's root, the garbage collection logs.
	nixGCLog = "var/log/wardcase-gc.log"
	// nixLock is the lock, under the store's root, that serialises the seed, the
	// collection and profile writes across the VMs sharing the store.
	nixLock = "var/wardcase.lock"
	// nixLockStaleMinutes is when a lock its holder never released is broken, and
	// nixLockWait how many seconds a session waits before failing.
	nixLockStaleMinutes = "20"
	nixLockWait         = "1500"
	// nixLockTouchSeconds is how often a running build refreshes the lock.
	nixLockTouchSeconds = "60"
	// nixKeepGenerations is how long a superseded dev-shell generation stays rooted:
	// another VM sharing the store may still run from it, and a collection by a
	// later session would delete its binaries mid-job.
	nixKeepGenerations = "1d"
	// nixDevEnvs is where, under the store's root, each repo's dev-shell
	// environment is cached by the hash of its flake.nix and flake.lock.
	nixDevEnvs = "var/wardcase/devenv"
)

// nixFullHint is printed when a dev shell build runs the shared store out of
// space: what to stop and how to grow the volume.
const nixFullHint = "wardcase: the Nix store volume is full. Stop the sessions " +
	"using it (wardcase and factory-runner jobs), eject it, grow it with " +
	"`hdiutil resize " +
	"-size 40g ~/.local/state/wardcase/nix-store.sparsebundle`, and start again."

// flakeInputs lists a flake.lock's direct GitHub inputs as "name owner repo rev".
const flakeInputs = `.nodes as $n | $n.root.inputs | to_entries[]
  | select(.value | type == "string") | .key as $k | $n[.value].locked
  | select(.type == "github") | "\($k) \(.owner) \(.repo) \(.rev)"`

// nixScript is the part of a session's setup that enters the checkout's flake dev
// shell, or "" when neither NixStore nor ImageNix is set. Inputs and binaries
// come through the egress proxy's read-only nixsrc and nixcache routes
// (docs/engineering/wardcase.md).
func (s *ContainerSandbox) nixScript(proxyURL string) string {
	if s.NixStore == "" {
		if !s.ImageNix {
			return ""
		}
		return nixSetup(nixMount, nixSeed, proxyURL, noCollect, true)
	}
	return s.nixScriptAt(nixMount, nixSeed, proxyURL)
}

func (s *ContainerSandbox) nixScriptAt(root, seed, proxyURL string) string {
	return nixSetup(root, seed, proxyURL, s.NixStoreMax, true)
}

// nixSetup is the dev-shell script for a store at root: seeded from seed, with
// substituters from proxyURL (empty: Nix's own), collected above limit bytes
// (<= 0: the default). With tunnel, fixed-output fetches go through the proxy's
// CONNECT tunnel; without it they go direct, to hosts the sandbox's policy allows.
func nixSetup(root, seed, proxyURL string, limit int64, tunnel bool) string {
	// A negative limit never collects: the sandbox's store is its own and goes
	// with it.
	collect := limit >= 0
	def := limit == 0
	// Without a proxy Nix keeps its own substituters (cache.nixos.org).
	substituters := ""
	if proxyURL != "" {
		substituters = "substituters = " + proxyURL + "/nixcache/"
	}
	lock := root + "/" + nixLock
	var b strings.Builder
	// An atomic mkdir is the lock: flock is not on macOS, where the tests run.
	b.WriteString("nix_lock() {\n  n=0\n  until mkdir " + lock + " 2>/dev/null; do\n" +
		"    [ -z \"$(find " + lock + " -prune -mmin +" + nixLockStaleMinutes +
		" 2>/dev/null)\" ] || rmdir " + lock + " 2>/dev/null\n" +
		"    n=$((n + 1))\n    [ \"$n\" -lt " + nixLockWait + " ] || " +
		"{ echo 'wardcase: cannot lock " + root + "' >&2; exit 1; }\n" +
		"    sleep 1\n  done\n}\nnix_unlock() { rmdir " + lock + " 2>/dev/null; }\n")
	b.WriteString("mkdir -p " + root + "/var/log 2>/dev/null\nnix_lock\n")
	// Seed only a store with nothing in it: a populated one without its profile
	// is a dead or broken mount, and copying over it makes things worse.
	// No -p: the mount point's own times and owner cannot be set, and would fail.
	b.WriteString("if [ ! -e " + root + "/var/nix/profiles/default ]; then\n" +
		"  if [ -n \"$(ls -A " + root + "/store 2>/dev/null)\" ]; then\n" +
		"    nix_unlock\n    echo 'wardcase: /nix is not empty but has no default " +
		"profile; the store mount is broken' >&2\n    exit 1\n  fi\n" +
		"  cp -RP " + seed + "/. " + root + "/ || { nix_unlock; echo 'wardcase: seeding " +
		root + " from " + seed + " failed' >&2; exit 1; }\nfi\n")
	b.WriteString("export PATH=" + root + "/var/nix/profiles/default/bin:$PATH\n")
	// No sandbox or build users: the VM is the sandbox, and it holds no capabilities.
	b.WriteString("export NIX_CONFIG='experimental-features = nix-command flakes\n" +
		"sandbox = false\nbuild-users-group =\n" + substituters + "'\n")
	// The collection's output goes to a log in the store: on the job's stderr it
	// would lead every failure message ahead of the command that failed. The
	// volume holds only the store, so its used space is the store's size: a `du`
	// would open every inode, and the host keeps a descriptor for each.
	if collect {
		b.WriteString(nixCollectScript(root, limit, def))
	}
	// A cold build needs room for another nixpkgs: short of it, drop what is
	// unused and collect first.
	room := ""
	if collect {
		room = "    avail=$(df -Pk " + root + " 2>/dev/null | awk 'NR == 2 { print $4 }')\n" +
			"    if [ -n \"$avail\" ] && [ \"$avail\" -lt " +
			strconv.FormatInt(nixHeadroom/kib, 10) + " ]; then\n" +
			"      { nix_stale; nix store gc || true; } >>" + root + "/" + nixGCLog +
			" 2>&1\n    fi\n"
	}
	b.WriteString("if [ -f flake.nix ]; then\n")
	// The profile roots the dev shell against the store's GC, one per repo with
	// its older generations wiped.
	b.WriteString("  dev=$(git config --get remote.origin.url 2>/dev/null | " +
		"sed 's|.*/||; s|\\.git$||')\n" +
		"  [ -n \"$dev\" ] || dev=$(basename \"$PWD\")\n" +
		"  profile=" + root + "/var/nix/profiles/devshell-$dev\n")
	// Evaluating the flake unpacks and reads all of nixpkgs, so the environment
	// is cached by the flake's hash and only a changed flake evaluates it again.
	b.WriteString("  sum=$(cat flake.nix flake.lock 2>/dev/null | " +
		"{ sha256sum 2>/dev/null || shasum -a 256; } | cut -c1-32)\n" +
		"  devenvs=" + root + "/" + nixDevEnvs + "\n" +
		"  devenv=$devenvs/$dev-$sum.sh\n" +
		"  if [ ! -s \"$devenv\" ] || [ ! -e \"$profile\" ]; then\n" +
		"    mkdir -p \"$devenvs\"\n" + room +
		"    nix profile wipe-history --older-than " + nixKeepGenerations +
		" --profile \"$profile\" >>" + root + "/" +
		nixGCLog + " 2>&1 || true\n")
	// On ENOSPC the log names the next step, not just the failed build.
	hint := ""
	if collect {
		hint = "      grep -q 'No space left' \"$devenv.err\" && echo '" + nixFullHint +
			"' >&2\n"
	}
	prefix := ""
	if proxyURL != "" && tunnel {
		// The proxy tunnels fixed-output fetches (a tool built from source) to
		// its fetch hosts when nix is given it.
		prefix = "env https_proxy=" + proxyURL + " "
	}
	// A cold build outlives the stale timeout, so the lock's mtime is refreshed
	// while it runs; the loop ends with the session or once the lock is gone.
	b.WriteString("    ( while kill -0 $$ 2>/dev/null && [ -d " + lock + " ]; do " +
		"sleep " + nixLockTouchSeconds + "; touch " + lock + " 2>/dev/null; done ) " +
		"</dev/null >/dev/null 2>&1 &\n" +
		"    keep=$!\n")
	b.WriteString("    if ( set --\n")
	if proxyURL != "" {
		// Locked GitHub inputs come as tarballs by their pinned revision.
		b.WriteString("      if [ -f flake.lock ]; then\n        list=$(jq -r '" +
			flakeInputs + "' flake.lock)\n        while read -r in owner repo rev; do\n" +
			"          [ -n \"$in\" ] || continue\n" +
			"          set -- \"$@\" --override-input \"$in\" " +
			"\"tarball+" + proxyURL + "/nixsrc/$owner/$repo/tar.gz/$rev\"\n" +
			"        done <<EOF\n$list\nEOF\n      fi\n")
	}
	b.WriteString("      " + prefix + "nix print-dev-env --profile \"$profile\" " +
		"--option substitute true --option connect-timeout 30 " +
		"--no-write-lock-file \"$@\" path:.\n" +
		"    ) >\"$devenv.tmp\" 2>\"$devenv.err\"; then\n" +
		"      kill $keep 2>/dev/null\n      cat \"$devenv.err\" >&2\n" +
		"      rm -f \"$devenvs/$dev\"-*.sh \"$devenv.err\"\n" +
		"      mv \"$devenv.tmp\" \"$devenv\"\n" +
		"    else\n      kill $keep 2>/dev/null\n      cat \"$devenv.err\" >&2\n" +
		hint +
		"      rm -f \"$devenv.tmp\" \"$devenv.err\"\n" +
		"      nix_unlock\n" +
		"      echo 'wardcase: building the flake dev shell failed' >&2\n      exit 1\n" +
		"    fi\n  fi\n  touch \"$devenv\" 2>/dev/null\n")
	// The dev shell's own command runs without the proxy variable.
	b.WriteString("fi\nnix_unlock\nif [ -f flake.nix ]; then\n" +
		"  set -- bash -c '. \"$0\"; unset https_proxy; exec \"$@\"' " +
		"\"$devenv\" \"$@\"\nfi\n")
	return b.String()
}

// nixCollectScript reads the volume's df into cap, used and avail, collects when
// used passes the limit (def: the capacity less nixHeadroom) and defines nix_stale.
func nixCollectScript(root string, limit int64, def bool) string {
	var b strings.Builder
	// An unset limit follows the volume: its capacity less the headroom.
	maxKB := strconv.FormatInt((limit+kib-1)/kib, 10)
	if def {
		maxKB = "$((cap - " + strconv.FormatInt(nixHeadroom/kib, 10) + "))\n" +
			"[ \"${cap:-0}\" -gt " + strconv.FormatInt(nixHeadroom/kib, 10) +
			" ] || max=" + strconv.FormatInt(defaultNixStoreMax/kib, 10)
	}
	b.WriteString("read -r cap used avail <<EOF\n$(df -Pk " + root +
		" 2>/dev/null | awk 'NR == 2 { print $2, $3, $4 }')\nEOF\n" +
		"max=" + maxKB + "\n" +
		"{ [ \"${used:-0}\" -le \"$max\" ] || nix store gc || true; } >>" +
		root + "/" + nixGCLog + " 2>&1\n")
	// Dev shells unused for a while: the cached environment and the profile
	// that roots the closure, so the next collection frees them.
	b.WriteString("nix_stale() {\n  for f in $(find " + root + "/" + nixDevEnvs +
		" -name '*.sh' -mtime +" + nixStaleDays + " 2>/dev/null); do\n" +
		"    n=$(basename \"$f\" .sh)\n    n=${n%-????????????????????????????????}\n" +
		"    rm -f \"$f\" " + root + "/var/nix/profiles/devshell-$n " +
		root + "/var/nix/profiles/devshell-$n-[0-9]*-link\n  done\n}\n")
	return b.String()
}

// NixSetupScript is the script a sandbox runs before its command, for the image
// that bakes the repo's dev shell: it ends in `exec "$@"`.
func NixSetupScript() string {
	return nixSetup(nixMount, nixSeed, "", noCollect, false)
}

// noCollect is the limit that keeps a store from ever being collected.
const noCollect = -1
