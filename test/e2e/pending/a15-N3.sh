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

# N3: ctrl+c does nothing on the main screen, but quits the list of
# repositories and the error screen.
step "ctrl+c on the main screen quits as q does"
open "$repo"
keys ctrl+c
wait_exit 0
