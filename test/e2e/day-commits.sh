#!/bin/sh
# The user reviews the commits one at a time, and the agent amends one.
. "$(dirname "$0")/lib-day.sh"
change a.go 20 "// a new twenty"
in_repo git commit -am "change a"
change b.go 20 "// b new twenty"
in_repo git commit -am "change b"

step "a comment on a commit stays with the commit"
open "$repo"
wait_for "no changes"
text g
wait_for "change a" "change b"
text j
wait_cursor "change a"
keys enter
wait_for "Changes (1)" "// a new twenty"
text "]j"
comment "in the commit"
text b
wait_for "Changes (3)" "● 1 unsent comment"
wait_gone "💬"
text g
wait_for "Changes (1)" "💬 in the commit"
wait_cursor "// a new twenty"

step "a search opens the line on disk, if the commit has other code there"
noticed insert a.go 7 "// not in a commit"
text /
keys tab
text "a new twenty"
wait_for "code 1 "
keys enter
wait_header a.go
wait_cursor "27  // a new twenty"
in_repo git checkout a.go

step "after an amend, g shows the list with the new commit"
text g
wait_for "Changes (1)"
text G
wait_cursor "change a"
text k
wait_cursor "change b"
keys enter
wait_for "Changes (1)" "// b new twenty"
text b
echo amended >> "$repo/b.go"
in_repo git commit -a --amend -m "change b better"
wait_line "M b.go" "+2 -1"
text g
wait_for "commits · 3 over main" "change b better"
keys escape

step "the review names the line in the commit"
text s
wait_for "sent 1 comment to agent"
got agent "a.go:20" "+// a new twenty" "in the commit"
quit
