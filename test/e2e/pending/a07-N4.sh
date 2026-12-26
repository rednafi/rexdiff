#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N4: a click on the "▸" of a folded block in the pull request does nothing.
# A click opens a "▸" directory and a fold of the diff.
step "a click on a folded block opens it"
start "$repo" -config "$config"
resize 150 30
wait_for "Changes (5)"
text 3
click "▸ The logs"
wait_seconds=5
wait_for "▾ The logs" "A hidden line."
