#!/bin/sh
# The agent deletes, moves and restores the files that the user reads.
. "$(dirname "$0")/lib-day.sh"
change a.go 20 "// a new twenty"
change b.go 20 "// b new twenty"
echo extra >> "$repo/doc.md"

step "the text in the box stays when its file goes away"
open "$repo"
wait_for "Changes (3)"
text f
wait_header b.go
text "]j"
wait_cursor "// b new twenty"
comment first
text "cin progress"
wait_for "│ in progress"
noticed rm "$repo/b.go"
wait_for "│ in progress" "enter save"
keys enter
wait_for "D b.go"
text l
wait_for "Comments (2)" first "in progress"
keys escape

step "the agent gets both comments, marked as stale"
text s
wait_for "sent 2 comments to agent"
got agent "b.go:20 (stale)" first "in progress"

step "the comment of a file that comes back is fresh again"
text F
wait_header a.go
text "]j"
comment "on a"
cp "$repo/a.go" "$work/a.go"
rm "$repo/a.go"
wait_line "D a.go" "●1"
cp "$work/a.go" "$repo/a.go"
wait_for "💬 on a"
wait_gone stale

step "the comment and the cursor go with a file that moves, and the review has its new name"
goto 20 "// a new twenty"
mkdir "$repo/pkg"
in_repo git mv a.go pkg/a.go
wait_for "a.go → pkg/a.go" "💬 on a"
wait_cursor "// a new twenty"
text s
wait_for "sent 1 comment to agent"
got agent "pkg/a.go:20" "on a"

step "when the file on the screen goes away, the next one shows and not the first one"
noticed write_file "$repo/bb.txt" new
click_row bb.txt
wait_header bb.txt
rm "$repo/bb.txt"
wait_header doc.md
quit
