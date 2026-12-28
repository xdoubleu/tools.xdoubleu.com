#!/usr/bin/env bash
# Writes stdin to a file of root's on the server. Not `install /dev/stdin`: the server's
# (uutils) can't replace a file that way. Usage: write-file.sh <user@host> <mode> <path>
set -euo pipefail
ssh "$1" "sudo sh -c 'umask 077; cat >$3.new && chmod $2 $3.new && mv $3.new $3'"
