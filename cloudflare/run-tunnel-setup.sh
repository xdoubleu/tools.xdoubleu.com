#!/usr/bin/env bash
# Runs tunnel-setup.sh on the server, apart from this SSH connection: that may go
# through the very tunnel the script restarts. Usage: run-tunnel-setup.sh <user@host>
set -euo pipefail
host=$1
cd "$(dirname "$0")"

ssh "$host" sudo install -m 700 /dev/stdin /usr/local/sbin/tunnel-setup <tunnel-setup.sh
# The unit of the last run stays, for its result.
ssh "$host" 'sudo systemctl stop tunnel-setup 2>/dev/null; sudo systemctl reset-failed tunnel-setup 2>/dev/null
	sudo systemd-run --quiet --no-block --unit=tunnel-setup --remain-after-exit --property=Type=oneshot /usr/local/sbin/tunnel-setup'

for _ in $(seq "${TRIES:-40}"); do
	sleep "${WAIT:-5}"
	# No answer while the tunnel restarts.
	state=$(ssh -o ConnectTimeout=5 "$host" systemctl show --property=ActiveState --value tunnel-setup) || continue
	case $state in
	active)
		echo "the tunnel is connected"
		exit 0
		;;
	failed)
		ssh "$host" sudo journalctl --unit=tunnel-setup --lines=30 --output=cat || true
		break
		;;
	esac
done
echo "::error::The tunnel's setup on the server didn't finish."
exit 1
