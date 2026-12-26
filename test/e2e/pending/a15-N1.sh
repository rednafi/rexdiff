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

# typed_text TEXT opens an empty comment box and checks that the up key brings
# TEXT back.
typed_text() {
	text c
	wait_for "enter save"
	keys up
	wait_for "│ $1"
}

# N1: two rexdiffs close with a half-typed comment in each. restoreUnsent
# keeps the text of only one, and deletes the file of the other.
step "the typed text of two rexdiffs comes back"
open "$repo"
goto 1 "# Title"
text c
wait_for "enter save"
text "first half"
wait_for "│ first half"
one=$block
open "$repo"
goto 1 "# Title"
text c
wait_for "enter save"
text "second half"
wait_for "│ second half"
close_pane
block=$one
close_pane
open "$repo"
goto 1 "# Title"
typed_text ""
wait_for "first half" "second half"
