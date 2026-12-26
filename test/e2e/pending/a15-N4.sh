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

# N4: Rex starts with mode 2027 (grapheme clusters) on. rexdiff leaves it off.
step "rexdiff leaves mode 2027 of the terminal as it was"
open "$repo"
text q
wait_exit 0
rex block call -s "$session" -b "$block" modes | jq -e ".modes[] | select(.number == 2027) | .set == .default" > /dev/null || fail "mode 2027 is off"
