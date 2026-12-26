#!/bin/sh
# The mouse: what each click, drag and turn of the wheel does.
. "$(dirname "$0")/lib.sh"

step "a click on a tab opens it"
start "$repo" -config "$config"
resize 150 30
wait_for "Changes (5)" "README.md  +1 -1" "send → 1 agent"
click "2 Files"
wait_for "Files (5)"
click "3 PR"
wait_for "Add b #7"
click "1 Changes"
wait_for "Changes (5)"

step "a click on a scope picks it, a click on the base or the commits lists them, and one outside closes the list"
click branch
wait_for "vs main ▾" "Changes (6)"
click "vs main ▾"
wait_line "▶ main" "default current"
click "  feat"
wait_cursor feat
click "▶ feat"
wait_for "vs feat ▾" "Changes (5)"
click "last turn"
wait_for "waiting for the first turn"
# Put the base back, because rexdiff remembers it.
text B
text main
keys enter
wait_for "vs main ▾" "Changes (6)"
click commits
wait_for "commits · 1 over main"
mouse 0 2 20 M
mouse 0 2 20 m
wait_gone "commits · 1 over main"
wait_for "vs main ▾"
click commits
click "▶ $(git -C "$repo" rev-parse --short=7 HEAD)"
wait_for "Changes (1)" "var B = 2"
wait_gone "commits · 1 over main"
click " ▾"
wait_for "commits · 1 over main"
keys escape
wait_gone "commits · 1 over main"
click uncommitted
wait_for "Changes (5)"

step "a click on a file opens it, a double click copies its path"
click "M long.txt"
wait_header long.txt
clicks 0 "M a.go" 2
wait_header a.go
wait_for "copied 4 chars"
copies a.go

step "a click on a line moves the cursor there and ends a selection"
click "x := 2"
wait_cursor "x := 2"
text vj
wait_line "┃" "x := 2"
click "package a"
wait_cursor "package a"
wait_gone "┃"

step "the right and the middle button do nothing"
for button in 1 2; do
	clicks $button "M long.txt" 1
	clicks $button "return x" 1
	clicks $button "2 Files" 1
done
text j
wait_cursor "2  2"
wait_header a.go

step "a double click copies a word, a triple click copies the line"
clicks 0 "return x" 2
copies return
clicks 0 "x := 2" 3
copies "	x := 2"

step "a drag copies upward, over removed lines, and to the file list"
drag "() int" "ckage a"
copies "ckage a

func A("
drag "return 1" "return x"
copies "return 1
	x := 2
	r"
set -- $(at "return x")
mouse 0 "$1" "$2" M
mouse 32 130 "$2" M
mouse 0 130 "$2" m
copies "return x"
wait_header a.go

step "a double click on a fold opens it, and copies nothing"
click "M long.txt"
wait_header long.txt
echo mine > "$work/clip"
clicks 0 "⋯ 32 unmodified lines" 2
wait_for "line 20"
goto 20 "line 20"
copies mine

step "a drag past the bottom scrolls and copies"
resize 150 10
goto 2 "line 2"
wait_gone "line 12"
set -- $(at "line 2")
mouse 0 "$1" "$2" M
i=0
while [ $i -lt 12 ]; do
	mouse 32 "$1" 10 M
	i=$((i + 1))
done
wait_for "line 14"
wait_gone "line 2 "
mouse 0 "$1" 10 m
scrolled() { file_has "$work/clip" "line 2" "line 14"; }
poll "the clipboard does not hold the lines that scrolled" scrolled
resize 150 30

step "a click on the agent sends the review"
click "M a.go"
click "x := 2"
comment "by mouse"
click "send → 1 agent"
wait_for "sent 1 comment to agent"
wait_gone "💬"
click "send → 1 agent"
wait_for "no comments yet"

step "in rendered Markdown, a drag over a link copies and does not open it"
click "M README.md"
wait_header README.md
: > "$work/opened"
text m
wait_for "• one"
drag "https://example.com/x" "example.com/x"
copies "https://e"
[ ! -s "$work/opened" ] || fail "the drag opens the link"
text m
wait_for "# Title"

step "side by side, a drag copies one side, and an old line number takes a comment"
click "M a.go"
resize 220 30
text "|"
wait_line "return 1" "x := 2"
drag "package a" "return 1"
copies "package a

func A() int {
	r"
set -- $(at "x := 2")
y=$(line_of "return x")
mouse 0 "$1" "$2" M
mouse 32 "$1" "$y" M
mouse 0 "$1" "$y" m
copies "x := 2
	r"
y=$(line_of "return 1")
mouse 0 3 "$y" M
mouse 0 3 "$y" m
wait_for "✎ a.go:4 (removed)"
keys escape
wait_gone "enter save"
text "|"
resize 150 30

many=$work/many
mkdir -p "$many/dir"
cd "$many"
git init -q -b main
echo a > dir/one.txt
echo a > dir/two.txt
for i in $(numbered "" 10 59); do echo a > "f$i.txt"; done
numbered line 1 99 > f10.txt
git add . && git commit -qm first
echo b >> dir/one.txt
echo b >> dir/two.txt
for i in $(numbered "" 11 59); do echo b >> "f$i.txt"; done
numbered row 1 99 > f10.txt
cd "$root"

step "the wheel scrolls the part under the mouse, and a click then hits the row on the screen"
start "$many" -config "$config"
resize 150 20
wait_for "Changes (52)"
click "M f10.txt"
wait_header f10.txt
wait_for "line 1 "
wheel 65 "M f10.txt" 5
wait_for "M f25.txt" "line 1 "
wait_gone "▾ dir/"
click "M f25.txt"
wait_header f25.txt
wheel 64 "M f25.txt" 9
wait_for "▾ dir/"
click "M f10.txt"
wait_header f10.txt
wheel 65 "line 2 " 5
wait_for "line 25 " "▾ dir/"
wait_gone "line 2 "
click "line 25 "
wait_cursor "line 25 "
wheel 64 "line 25 " 9
wait_for "line 2 "
wait_gone "▶"
