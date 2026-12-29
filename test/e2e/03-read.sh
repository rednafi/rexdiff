#!/bin/sh
# Section 3: movement in the diff and in the file list, and what each kind of file shows.
. "$(dirname "$0")/lib.sh"

step "rexdiff opens with the changes, finds the agent and labels its block"
start "$repo" -config "$config"
resize 150 30
wait_for "Changes (5)" "README.md  +1 -1" "send → 1 agent"
labeled() { rex api call -s "$session" session.list_blocks '{}' | jq -e --arg b "$block" '.blocks[] | select(.block_id == $b and .label == "rexdiff")' > /dev/null; }
poll "rexdiff does not label its block" labeled

step "j and k, and the arrow keys, move one line"
text j
wait_cursor "# Title"
keys down
text j
wait_cursor "Some text."
text k
wait_cursor "2  2"
keys up
wait_cursor "# Title"

step "f and F go to the next and previous file"
for file in a.go gone.txt long.txt wide.txt; do
	text f
	wait_header "$file"
done
text F
wait_header long.txt

step "the sideways wheel, and Shift with the wheel, scroll a cut line to its end"
text fw
wait_header wide.txt
wait_gone needle
wheel 67 "wide.txt  +1 -1" 90 # more than the line has
text j                       # rexdiff read all the wheel events
wait_cursor "1  1"
wait_for "needle changed"
wheel 66 "wide.txt  +1 -1" 30
wait_gone needle
wheel 69 "wide.txt  +1 -1" 30
wait_for "needle changed"
quit

# This repository has one file of each kind. The list shows dir/sub/two.txt, dir/one.txt, a.txt, add.txt,
# bin.dat and so on, in this order.
moves=$work/moves
mkdir -p "$moves/dir/sub"
cd "$moves"
git init -q -b main
numbered row 1 200 > a.txt
echo one > dir/one.txt
echo two > dir/sub/two.txt
printf 'x\r\ny\r\nz\r\n' > crlf.txt
printf 'p\nq' > eof.txt
printf 'x\ny\nz\n' > lf.txt
echo ok > mode.sh
numbered same 1 20 > old.txt
numbered both 1 20 > was.txt
printf 'a\0b\n' > bin.dat
echo z > z.txt
git add . && git commit -qm first
{ echo top; numbered row 2 99; echo middle; numbered row 101 199; echo bottom; } > a.txt
numbered add 1 100 > add.txt
echo ONE > dir/one.txt
echo TWO > dir/sub/two.txt
printf 'x\r\nY\r\nz\r\n' > crlf.txt
printf 'x\r\ny\r\nz\r\n' > lf.txt
printf 'p\nq\n' > eof.txt
printf 'a\0c\n' > bin.dat
: > empty.txt
printf '%2100000s\n' '' > fat.txt
numbered n 1 50001 > huge.txt
chmod +x mode.sh
mv old.txt new.txt
{ numbered both 1 19; echo edited; } > now.txt
rm was.txt
{ printf 'START%3000sFINISH\n' '' | tr ' ' w; echo after; } > tall.txt
echo Z > z.txt
cd "$root"

# wait_list TEXT waits until the file list has the focus, with its cursor on
# the row TEXT.
wait_list() { wait_line "│▎$1"; }

# wait_file NAME TEXT... goes to the next file and waits for its header and
# its text.
wait_file() {
	text f
	wait_header "$1"
	shift
	wait_for "$@"
}

step "f stops at the last file and F at the first one"
start "$moves" -config "$config"
resize 130 16
wait_for "Changes (16)"
wait_header dir/sub/two.txt
text Ff
wait_header dir/one.txt
keys tab end
wait_header z.txt
keys tab
text fF
wait_header tall.txt

step "the arrow keys, the page keys, Home and End move in the file list when it has the focus"
keys tab home
wait_list "▾ dir/"
keys down
wait_list "  M sub/two.txt"
wait_header dir/sub/two.txt
keys down down up
wait_list "  M one.txt"
wait_header dir/one.txt
keys end down
wait_list "M z.txt"
wait_header z.txt
keys pageup pageup
wait_list "▾ dir/"
keys pagedown pagedown
wait_list "M z.txt"

step "Enter goes from a file of the list to its code, and folds or opens a directory"
keys home down enter
wait_line "│   M sub/two.txt"
wait_header dir/sub/two.txt
text j
wait_cursor two
keys tab home enter
wait_list "▸ dir/"
keys enter
wait_list "▾ dir/"

step "the left arrow key folds a directory of the list, the right one and a click open it"
keys left
wait_list "▸ dir/"
wait_gone "M sub/two.txt" "M one.txt"
keys down
wait_list "M a.txt"
wait_header a.txt
# A folded directory stays folded after a reload.
echo more >> "$moves/a.txt"
wait_for "+4 -3"
wait_gone "M sub/two.txt"
keys home right
wait_list "▾ dir/"
wait_for "M sub/two.txt" "M one.txt"
click "▾ dir/"
wait_list "▸ dir/"
wait_gone "M sub/two.txt"
click "dir/" # not the same cell again, because a double click copies the path
wait_for "M sub/two.txt"
text z
wait_gone "Changes (16)"
keys tab
wait_list "▾ dir/"

step "F and [ go to a file in a folded directory, and open it"
keys left
wait_list "▸ dir/"
keys down tab
wait_header a.txt
text F
wait_header dir/one.txt
wait_for "▾ dir/"
click "▾ dir/"
wait_list "▸ dir/"
keys down tab
wait_header a.txt
text "[["
wait_header dir/one.txt
keys tab home
wait_list "▾ dir/"

step "the wheel over the file list scrolls only the list"
keys down
wait_header dir/sub/two.txt
wheel 65 "M one.txt" 9
wait_for "M z.txt"
wait_gone "▾ dir/" "M one.txt"
wait_header dir/sub/two.txt
wheel 64 "M z.txt" 9
wait_for "▾ dir/"
wait_gone "M z.txt"
# The next move brings the cursor of the list back.
wheel 65 "M one.txt" 9
wait_gone "▾ dir/"
keys down
wait_list "  M one.txt"

step "] goes through the changes, then a second press opens the next changed file"
keys down tab
wait_header a.txt
text "]"
wait_cursor "row 1 "
text "]"
wait_cursor "row 100"
text "]"
wait_cursor "row 200"
wait_gone "] next file"
text "]"
wait_for "] next file"
wait_cursor "row 200"
keys escape
wait_gone "] next file"
# After Esc or a move, the first press only asks again.
text "]"
wait_for "] next file"
text j
wait_cursor bottom
text "]"
wait_for "] next file"
wait_header a.txt
text "]"
wait_header add.txt
wait_cursor "add 1 "

step "] and [ skip the files without lines to show, and [ opens the last change"
text "]]"
wait_header crlf.txt
wait_cursor "2    ▎ y"
text "[["
wait_header add.txt
text "["
wait_for "[ prev file"
text "["
wait_header a.txt
wait_cursor "row 200"

step "] says why it cannot go to a change"
text "v]"
wait_for "esc clears the selection first"
keys escape
text "2]"
wait_for "press 1 for the changes"
text 1
wait_cursor "row 200"

step "Home and End go to the first and the last line, and the cursor stops there"
keys home
wait_cursor "@@ -1,4 +1,4 @@"
keys up up down
wait_cursor "row 1 "
keys end
wait_cursor more
keys down down up
wait_cursor bottom

step "the page keys move a page, ctrl+d and ctrl+u half a page"
wait_file add.txt "add 1 "
keys home pagedown # a page is the 13 lines of code
wait_cursor "add 13 "
keys pagedown
wait_cursor "add 26 "
keys pageup
wait_cursor "add 13 "
keys ctrl+d
wait_cursor "add 19 "
keys ctrl+u
wait_cursor "add 13 "
keys pageup pageup
wait_cursor "@@ -1,0 +1,100 @@"
keys end pageup pagedown pagedown
wait_cursor "add 100 "

step "the wheel over the code scrolls it and leaves the cursor"
keys home down
wait_cursor "add 1 "
wheel 65 "add 5 " 2
until_screen eval 'shows "add 6 " "add 18 " && lacks "add 5 " "add 19 " "▶"'
wheel 65 "add 7 " 40
until_screen eval 'shows "add 88 " "add 100 " && lacks "add 87 "'
wheel 64 "add 90 " 40
until_screen eval 'on_line "▶" "add 1 " && lacks "add 13 "'
wheel 65 "add 5 " 9
wait_gone "▶"
text j
wait_cursor "add 2 "

step "a line taller than the screen scrolls to its end"
keys tab end up tab
wait_header tall.txt
wait_for START
lacks FINISH || fail "the line is not taller than the screen"
text jj
wait_gone START
keys pagedown pagedown
wait_for FINISH
wait_gone after
text j
wait_cursor after
text k
until_screen eval 'shows "▶" FINISH && lacks after START'
keys home
wait_for START

step "a file that is binary, too large or empty, or has only a new mode, shows a note"
resize 130 24 # shows the whole list
wait_line bin.dat binary
wait_line fat.txt "too large"
wait_line huge.txt "too large"
click "M bin.dat"
wait_header bin.dat
wait_for "binary file · no line comments"
click "A fat.txt"
wait_header fat.txt
wait_for "file too large to show"
wait_file huge.txt "file too large to show"
click "A empty.txt"
wait_header empty.txt
wait_for "no change to the content"
click "M mode.sh"
wait_header mode.sh
wait_for "mode changed from 100644 to 100755"

step "a renamed file shows both names, and only the lines that changed"
wait_file "old.txt → new.txt" "renamed from old.txt, no change to the content"
wait_file "was.txt → now.txt" "⋯ 16 unmodified lines" "both 20" edited
wait_gone "both 16"

step "CRLF and a missing newline at the end show only where they change"
click "M crlf.txt"
wait_header crlf.txt
wait_line "2    ▎ y"
wait_line "2 ▎ Y"
lacks "^M" || fail "a CRLF file shows its line endings"
click "M lf.txt"
wait_header lf.txt
wait_line "1    ▎ x"
wait_line "1 ▎ x^M"
click "M eof.txt"
wait_header eof.txt
wait_line "2    ▎ q" "\\ No newline at end of file"
until_screen eval '! on_line "2 ▎ q" "No newline"'

quit
