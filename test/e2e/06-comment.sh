#!/bin/sh
# Section 6: how to write a comment.
. "$(dirname "$0")/lib.sh"

# numbers FROM TO [COLUMN] drags over the line numbers, from the line with
# FROM to the line with TO. The same line twice is a click. COLUMN is in the
# old numbers by default.
numbers() {
	wait_for "$1" "$2"
	set -- "$(line_of "$1")" "$(line_of "$2")" "${3:-4}"
	mouse 0 "$3" "$1" M
	mouse 32 "$3" "$2" M
	mouse 0 "$3" "$2" m
}

# box_on PLACE LINE waits for the comment box of PLACE right below the line
# with LINE, then closes it. A message hides PLACE for 4 seconds, so use it
# where no message shows. An empty box closes without a message.
box_on() {
	until_screen box_below "$1" "$2"
	keys escape
	poll "esc does not close the box" box_closed
}
box_closed() { capture; lacks "enter save"; }
box_below() {
	shows "✎ $1  enter save" "$2" &&
		printf '%s\n' "$screen" | sed -n "$(($(line_of "$2") + 1))p" | grep -q '^    │ '
}

# copied TEXT copies the comments, checks the copy, and so drops them.
copied() {
	text y
	wait_gone "💬"
	poll "the clipboard does not hold: $1" file_is "$work/clip" "$1"
}

notes=$work/notes
mkdir "$notes"
cd "$notes"
git init -q -b main
numbered line 1 40 > code.txt
printf 'a\0b' > data.bin
printf '%300s\n' '' | tr ' ' w > wide.txt
git add . && git commit -qm first
{ echo "line 1"; echo "new 2"; numbered line 3 37; echo "new 38"; numbered line 39 40; } > code.txt
printf 'a\0c' > data.bin
printf '%300s end\n' '' | tr ' ' w > wide.txt
cd "$root"
start "$notes" -config "$config"
resize 150 30
wait_for "Changes (3)" "⋯ 29 unmodified lines"

step "c opens the box below a removed, an added and an unchanged line"
text "]"
wait_cursor "line 2"
text c
box_on "code.txt:2 (removed)" "line 2"
text jc
box_on "code.txt:2" "new 2"
text jc
box_on "code.txt:3" "line 3"

step "v selects lines down or up, and v or esc clears them"
text vj
wait_for "j/k extend" "┃"
wait_cursor "line 4"
keys escape
wait_gone "j/k extend" "┃"
text vk
wait_for "j/k extend" "┃"
text v
wait_gone "j/k extend" "┃"
text vjjc
box_on "code.txt:3-5" "line 5"
wait_gone "┃"
text vkc
box_on "code.txt:4-5" "line 5"
click "line 3"
text vkk # up to the removed line
wait_cursor "line 2"
text "cfrom below"
keys enter
wait_for "💬 from below"
text d
wait_gone "💬"

step "a click on a line number opens the box"
numbers "line 2" "line 2"
box_on "code.txt:2 (removed)" "line 2"
numbers "new 2" "new 2"
box_on "code.txt:2" "new 2"
numbers "line 39" "line 39"
box_on "code.txt:39" "line 39"

step "a drag over the line numbers selects lines, down or up, also over a fold"
numbers "line 4" "line 36"
box_on "code.txt:4-36" "line 36"
wait_gone "┃"
numbers "line 37" "line 35"
box_on "code.txt:35-37" "line 37"

step "a selection that ends on a fold takes a comment on the lines before the fold"
keys home
click "line 4"
keys left
numbers "line 4" "⋯ 29 unmodified lines"
box_on "code.txt:4-5" "line 5"
click "line 4"
text vjjc
box_on "code.txt:4-5" "line 5"

step "a drag below the pane scrolls to the end of the file"
resize 150 10
wait_gone "line 40"
wait_for "line 4"
mouse 0 4 "$(line_of "line 4")" M
drag_down() {
	mouse 32 4 "$rows" M
	capture
	on_line "▶" "line 40"
}
poll "the drag does not reach line 40" drag_down
for i in 1 2 3 4 5 6 7 8 9; do drag_down || fail "the drag loses line 40"; done
wait_for "line 38" "line 39" "line 40" # the last line stays at the bottom
mouse 0 4 "$rows" m
box_on "code.txt:4-40" "line 40"
resize 150 30
keys home
wait_for "@@ -1,5 +1,5 @@" "line 40"

step "a click on the number of a fold or a header opens no box"
numbers "⋯ 29 unmodified lines" "⋯ 29 unmodified lines"
wait_cursor "line 6"
lacks "enter save" || fail "a click on a fold opens the comment box"
keys left
wait_for "⋯ 29 unmodified lines"
numbers "@@ -1,5 +1,5 @@" "@@ -1,5 +1,5 @@"
wait_cursor "@@ -1,5 +1,5 @@"
lacks "enter save" || fail "a click on a header opens the comment box"

step "the box of a wrapped line opens below its last row"
click "M wide.txt"
wait_header wide.txt
wait_for "wend"
numbers "wend" "wend"
box_on "wide.txt:1" "wend"
click "M code.txt"
wait_header code.txt

step "in split view, each side has its own line numbers to click and drag"
resize 220 30
text "|"
wait_line "line 2" "new 2"
numbers "new 2" "new 2"
box_on "code.txt:2 (removed)" "new 2"
new=$(column "2 ▎ new 2")
numbers "new 2" "new 2" "$new"
box_on "code.txt:2" "new 2"
numbers "line 1" "new 2"
box_on "code.txt:1-2 (removed)" "new 2"
numbers "new 2" "line 4" "$new"
box_on "code.txt:2-4" "line 4"

step "a comment on the old side shows in both views, and its box stays there when the split goes away"
numbers "new 2" "new 2"
text "on the old side"
keys enter
wait_for "💬 on the old side"
text "|"
until_screen eval '! on_line "line 2" "new 2"'
until_screen in_order "line 2" "💬 on the old side" "new 2"
text y
wait_gone "💬"
poll "the clipboard has no comment on the old side" file_has "$work/clip" "code.txt:2 (removed)" "-line 2" "on the old side"
text "|"
wait_line "line 2" "new 2"
numbers "new 2" "new 2"
wait_for "✎ code.txt:2 (removed)"
resize 150 30
box_on "code.txt:2 (removed)" "line 2"
resize 220 30
text "|"
until_screen eval '! on_line "line 2" "new 2"'
resize 150 30

step "shift+enter, alt+enter and ctrl+j start a new line"
click "line 3"
text c
text one
keys shift+enter
text two
keys alt+enter
text three
keys ctrl+j
text four
# The box has 3 lines and follows the cursor.
wait_for "│ two" "│ three" "│ four"
wait_gone "│ one"
keys up up up
wait_for "│ one"
keys enter
wait_for "💬 one" "       two" "       three" "       four"
copied "code.txt:3
 line 3
one
two
three
four"

step "long text wraps in the box and in the diff, and all of it is saved"
long_note="start $(printf '%40s' '' | sed 's/ /word /g')THE-END"
text c
text "$long_note"
wait_for "│ start word" THE-END
keys enter
wait_for "💬 start word" THE-END
copied "code.txt:3
 line 3
$long_note"

step "a comment takes wide, joined and right-to-left characters"
wide_note="日本語 😀 👩‍👩‍👧 é العربية"
text c
text "$wide_note"
wait_for "│ $wide_note"
keys enter
wait_for "💬 $wide_note"
copied "code.txt:3
 line 3
$wide_note"

step "a paste of many lines goes into the box and does not save it"
text c
wait_for "enter save"
printf '\033[200~if x {\r\n\ty()\r\n}\r\n\033[31mred\033[201~' | rex send -s "$session" -b "$block"
wait_for "enter save" "│     y()" "│ }" "red"
keys enter
wait_for "💬 if x {"
copied "code.txt:3
 line 3
if x {
    y()
}
red"

step "a comment takes more than 100 lines, and the box of the next one shows"
text c
wait_for "enter save"
paste "$(numbered row 1 100)"
wait_for "│ row 100"
keys shift+enter
text "after 100 lines"
wait_for "│ after 100 lines"
keys enter
wait_for "💬 row 1"
text c
text second
wait_for "│ second"
keys enter
wait_for "💬 second"
text y
wait_gone "💬"
poll "the clipboard does not hold both comments" file_has "$work/clip" "row 100" "after 100 lines" second

step "esc drops the text, the up arrow in an empty box brings it back, and enter in an empty box adds no comment"
text c
text "half a thought"
wait_for "│ half a thought"
keys escape
wait_for "not saved: ↑ in an empty comment box brings the text back"
lacks "half a thought" || fail "esc saves the comment"
text jc
wait_for "enter save"
keys up
wait_for "│ half a thought"
text ", now whole"
keys enter
wait_for "💬 half a thought, now whole"
copied "code.txt:4
 line 4
half a thought, now whole"
text c
wait_for "enter save"
text "  "
keys enter
wait_gone "enter save"
lacks "💬" "●" "comment added" || fail "a comment without text is saved"

step "the open box takes each key as text and ignores clicks elsewhere"
text c
text "q?sd"
wait_for "│ q?sd"
numbers "line 39" "line 39"
click "M wide.txt"
text "123/:"
wait_for "│ q?sd123/:"
wait_header code.txt
wait_cursor "line 4"

# scroll_away turns the wheel until the open box is off the screen.
scroll_away() {
	i=0
	while [ $i -lt 5 ]; do
		mouse 65 20 5 M
		i=$((i + 1))
	done
	wait_gone "q?sd123/:"
}

step "the box comes back when you type or paste after a scroll or a resize"
resize 150 10
wait_for "│ q?sd123/:"
scroll_away
text " a"
wait_for "│ q?sd123/: a"
resize 60 12
wait_for "│ q?sd123/: a"
scroll_away
paste b
wait_for "│ q?sd123/: ab"
resize 150 30
keys enter
wait_for "💬 q?sd123/: ab"
text d
wait_gone "💬"

step "c and v say why no line takes a comment"
keys home
text c
wait_for "no line to comment on here"
click "line 5"
text jv
wait_for "no line to select here"
text c
wait_for "no line to comment on here"
keys tab
text c
wait_for "press tab to go to the code"
keys tab
text fc
wait_header data.bin
wait_for "no line to comment on here"
text 3v
wait_for "no line to select here"
lacks "enter save" || fail "the comment box opens where no line is"
text 1F
wait_header code.txt

# saw_change waits until the watcher of rexdiff reports a changed file.
changes_seen() { grep 'msg=watch' "$work/log" | grep -c 'files=true' || true; }
saw_change() { poll "rexdiff does not see the change" eval '[ "$(changes_seen)" -gt "$seen" ]'; }

step "a reload waits until the box closes"
click "line 3"
text c
text "typed while"
wait_for "│ typed while"
seen=$(changes_seen)
{ echo "line 1"; echo "newer 2"; numbered line 3 37; echo "new 38"; numbered line 39 40; } > "$notes/code.txt"
saw_change
text " the agent works"
wait_for "│ typed while the agent works"
wait_cursor "line 3"
lacks "newer 2" || fail "the diff changes under the open box"
keys enter
wait_for "newer 2" "💬 typed while the agent works"
wait_line "3   3   line 3"

step "a comment stays if its file has no more changes when the box closes"
text c
text "too late"
wait_for "│ too late"
seen=$(changes_seen)
git -C "$notes" checkout -q code.txt
saw_change
keys enter
wait_for "Changes (2)"
text l
wait_for "Comments (2)" "code.txt:3  too late"
keys escape
wait_gone "Comments ("
discard
