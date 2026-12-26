#!/bin/sh
# The user goes to another branch and back, with comments that are not sent.
. "$(dirname "$0")/lib-day.sh"
change a.go 20 "// a new twenty"
in_repo git commit -am "change a"

step "a comment goes away with its branch, and comes back with it"
open "$repo" -scope branch
wait_for "vs main" "Changes (2)"
text "]j"
wait_cursor "// a new twenty"
comment "on feat"
in_repo git checkout main
wait_for "no changes"
text l
wait_for "Comments (1)" "on feat"
keys escape
in_repo git checkout feat
wait_for "Changes (2)" "💬 on feat"
wait_gone stale

step "a branch from this branch shows the commits of both"
in_repo git checkout -b feat2
echo d > "$repo/d.go"
commit "add d"
wait_for "Changes (3)" "vs main" "💬 on feat"

step "a stash hides the work, and a pop brings it back with its comment"
change b.go 20 "// b new twenty"
text u
wait_for "Changes (1)" "// b new twenty"
text "]j"
comment "on b"
in_repo git stash
wait_for "no changes"
in_repo git stash pop
wait_for "Changes (1)" "💬 on b"
wait_gone stale
in_repo git checkout b.go

step "a pane that closes on another branch keeps the comments"
in_repo git checkout main
close_pane
in_repo git checkout feat
open "$repo" -scope branch
wait_for "💬 on feat" "2 unsent comments"
text s
wait_for "sent 2 comments to agent"
got agent "a.go:20" "on feat" "b.go:20 (stale)" "on b"
quit
