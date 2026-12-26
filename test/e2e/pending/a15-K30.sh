#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# These rexdiffs get their own TMPDIR, so that a step can see what they leave.
mkdir -p "$work/tmp"

# open DIR FLAGS... starts rexdiff and waits for its changes.
open() {
	start_env "TMPDIR=$work/tmp" "$@" -config "$config"
	resize 150 30
	wait_for "Changes ("
}

# signal NAME sends the signal and waits until rexdiff stops.
signal() {
	kill "-$1" "$(process .child.pid)"
	poll "SIG$1 does not stop rexdiff" stopped
}

# K30: Bubble Tea and main both get SIGTERM, so the code is 0 or 1.
step "SIGTERM always gives the same exit code"
codes=
for i in 1 2 3 4 5 6 7 8; do
	open "$repo"
	signal TERM
	codes="$codes$(process .last_exit.exit_code)"
done
case $codes in 00000000 | 11111111) ;; *) fail "the exit codes are $codes" ;; esac
