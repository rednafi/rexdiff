#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# These rexdiffs get their own TMPDIR, so that a step can see what they leave.
mkdir -p "$work/tmp"

# draws TEXT reports whether the block shows TEXT, at any size.
draws() { screen=$(rex capture -s "$session" -b "$block"); shows "$@"; }

# open DIR FLAGS... starts rexdiff and waits for its changes.
open() {
	start_env "TMPDIR=$work/tmp" "$@" -config "$config"
	resize 150 30
	wait_for "Changes ("
}

# N2: q right after s opens the prompt before the send ends. Then the prompt
# stays and says that a comment will be lost, with "0 pending".
step "q right after s does not warn about comments that the agent got"
open "$repo"
goto 1 "# Title"
comment "sent then quit"
text sq
poll "the agent did not get the review" file_has "$work/agent.in" "sent then quit"
poll "the prompt still warns after the send" eval "stopped || { draws "sent 1 comment" && lacks "will be lost"; }"
