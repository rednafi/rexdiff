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

# K17
step "restored comments survive kill -9"
open "$repo"
goto 1 "# Title"
comment "keep me"
close_pane
open "$repo"
wait_for "💬 keep me"
signal KILL
open "$repo"
wait_for "💬 keep me"
