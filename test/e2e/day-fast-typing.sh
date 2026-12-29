#!/bin/sh
# A user who knows the keys types them in one go, and never looks.
. "$(dirname "$0")/lib-day.sh"
change a.go 20 "// a new twenty"
change b.go 20 "// b new twenty"
burst() { printf "$1" | rex send -s "$session" -b "$block"; }

step "a comment is on the right line of the next file"
open "$repo"
burst 'f]jcfast one\r'
wait_header b.go
wait_for "💬 fast one"

step "g and Enter open the newest commit"
burst 'g\r'
wait_for "Changes (1)" "package c"
wait_gone "commits · 1 over main"

step "B, a name and Enter pick the base"
burst 'Bfeat\r'
wait_for "vs feat" "Changes (2)"
burst 'Bmain\r'
wait_for "vs main" "Changes (3)"

step "a search opens the file or the line"
burst '/doc\r'
wait_header doc.md
burst '/\tpackage c\r'
wait_header c.go
wait_cursor "package c"

step "l and Enter go to the comment, and s and q send and quit"
burst 'l\r'
wait_header b.go
wait_cursor "// b new twenty"
burst s
wait_for "sent 1 comment to agent"
got agent "b.go:20" "fast one"
burst q
wait_exit 0
