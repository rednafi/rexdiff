#!/bin/sh
# A user who works with the mouse, in a change of 51 files.
. "$(dirname "$0")/lib-day.sh"
for i in $(numbered "" 10 60); do echo "// file $i" > "$repo/f$i.go"; done
commit "add files"
for f in "$repo"/f*.go; do echo "// more" >> "$f"; done

# click_twice TEXT clicks twice at one place, and waits for the cursor between.
click_twice() {
	wait_for "$1"
	set -- "$1" $(at "$1")
	press_at 0 "$2" "$3" 1
	wait_cursor "$1"
	press_at 0 "$2" "$3" 1
}

step "the wheel scrolls the file list, and a click shows the file under the mouse"
open "$repo"
wait_for "Changes (51)"
open_file f12.go
wheel 65 "M f12.go" 10
until_screen listed f40.go
open_file f40.go

step "in a scrolled list of matches, a second click opens the row of the first one"
text /.go
wait_for "files 54"
wheel 65 results 30
wait_for "▶ f37.go"
click_twice f29.go
wait_header f29.go

step "a drag over the line numbers comments on both lines, and a click edits the comment"
wait_for "// more"
set -- $(at "// more")
mouse 0 6 $(($2 - 1)) M
mouse 32 6 "$2" M
mouse 0 6 "$2" m
wait_for "✎ f29.go:1-2"
text "both lines"
keys enter
click "💬 both lines"
wait_for "enter save"
text "!"
keys enter
wait_for "💬 both lines!"

step "the tabs, the scopes and the agent take a click"
click "2 Files"
wait_for "Files (55)"
click "1 Changes"
click branch
wait_for "vs main" "Changes (52)"
click uncommitted
wait_for "Changes (51)"
click "send → 1 agent"
wait_for "sent 1 comment to agent"
got agent "f29.go:1-2" "both lines!"
quit
