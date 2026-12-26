#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N3: the key or a click of the scope that shows already moves the cursor to
# the top of the file and closes the folds.
step "the key of the scope that shows keeps the cursor"
start "$repo" -config "$config"
resize 150 30
wait_for "Changes (5)"
text fff
wait_header long.txt
goto '$' last
text u
# The help answers after u, so the next screen is the one after u.
text "?"
wait_for "pick commits"
keys escape
wait_gone "pick commits"
on_line "▶" last || fail "u moves the cursor away from the last line"
quit
