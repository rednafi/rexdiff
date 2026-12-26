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

# K19
step "closing rexdiff does not make a deleted repository again"
git clone -q "$repo" "$work/deleted"
echo new > "$work/deleted/a.go"
open "$work/deleted"
goto 1 new
comment lost
rm -rf "$work/deleted"
close_pane
[ ! -e "$work/deleted" ] || fail "the repository has $(cd "$work/deleted" && find . -type f)"
