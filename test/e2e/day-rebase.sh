#!/bin/sh
# The agent commits and rebases while the user types a comment.
. "$(dirname "$0")/lib-day.sh"
change a.go 20 "// a new twenty"

rebase() {
	in_repo git commit -am "change a"
	in_repo git checkout main
	insert a.go 5 "// from main"
	in_repo git commit -am "main moves"
	in_repo git checkout feat
	in_repo git rebase main
}

step "the box and its text stay during a commit and a rebase"
open "$repo" -scope branch
wait_for "vs main" "Changes (2)"
text "]j"
wait_cursor "// a new twenty"
text "cwhy this"
wait_for "│ why this" "enter save"
noticed rebase
text " way"
wait_for "│ why this way" "enter save"

step "the comment is on the line that the user saw, five lines further down"
keys enter
wait_for "💬 why this way"
wait_cursor "// a new twenty"
wait_line "25" "// a new twenty"
wait_gone stale
text s
wait_for "sent 1 comment to agent"
got agent "a.go:25" "+// a new twenty" "why this way"
quit
