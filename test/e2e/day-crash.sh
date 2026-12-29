#!/bin/sh
# The machine crashes in the middle of a review, three times.
. "$(dirname "$0")/lib-day.sh"
change a.go 20 "// a new twenty"

crash() {
	kill -9 "$(process .child.pid)"
	poll "rexdiff does not stop" stopped
	open "$repo"
}

step "a crash keeps the comment and the text in the box"
open "$repo"
text "]j"
wait_cursor "// a new twenty"
comment "before the crash"
text "chalf typed"
wait_for "│ half typed"
# rexdiff saves the text of an open box each second.
saved() { grep -qs "half typed" "$repo/.git/rexdiff/"*; }
poll "rexdiff does not save the text of the box" saved
crash
wait_for "💬 before the crash"
text "]c"
wait_for "enter save"
keys up
wait_for "│ half typed"
keys escape
wait_gone "enter save"

step "a second crash right after the start loses nothing"
crash
crash
wait_for "💬 before the crash"

step "a deleted comment does not come back after a crash"
text "]j"
text d
wait_for "comment deleted"
crash
wait_for "Changes (1)"
text l
wait_for "no comments yet"
[ "$(git -C "$repo" status --porcelain)" = " M a.go" ] || fail "rexdiff leaves files in the repository"
quit
