#!/bin/sh
# Section 3: folds, wrap, the sideways scroll, go to line and find.
. "$(dirname "$0")/lib.sh"

reading=$work/reading
mkdir -p "$reading"
cd "$reading"
git init -q -b main
# Line 60 is too long for the screen, so it can scroll sideways in its fold.
long_60() { sed "s/^line 60\$/& $(printf '%150s' '' | tr ' ' w)/"; }
numbered line 1 80 | long_60 > folds.txt
printf 'one\ntwo\nthree\n' > gone.txt
printf 'if x {\n\treturn 1\n}\n' > tab.go
long=$(printf '%100s' '' | sed 's/ /中/g')
printf 'x中中中中中中中中half\nxaaaaaaaaaaaaaaaahalf\n%sNEEDLE 尾\nend\n' "$long" > wide.txt
git add . && git commit -qm first
{ echo top; numbered line 2 39; echo middle; numbered line 41 79; echo last; } | long_60 > folds.txt
git rm -q gone.txt
printf 'if x {\n\treturn 1 // after%s\tafter the tab\n}\n' "$(printf '%200s' '' | tr ' ' w)" > tab.go
printf 'x中中中中中中中中half\nxaaaaaaaaaaaaaaaahalf\n%sNEEDLE 尾 new\nend\n' "$long" > wide.txt
: > empty.txt
printf '# Doc\n\nSome *slanted words* here.\n\n- item\n' > zdoc.md
cd "$root"
start "$reading" -config "$config"
resize 120 24
wait_for "Changes (6)" "no change to the content"

step "a file without lines has nothing to find, wrap or scroll"
keys ctrl+f
text tw
wait_line "find tw" "nothing to find here"
keys escape
text w
wait_for "no code to wrap here"
keys right
wait_for "no code to scroll here"

step "a click on a fold opens it, the left arrow key closes only that fold, and it stays open behind another file"
text f
wait_header folds.txt
click "⋯ 33 unmodified lines"
wait_cursor "line 44"
wait_for "⋯ 32 unmodified lines"
click "⋯ 32 unmodified lines"
wait_cursor "line 5"
keys left
wait_cursor "⋯ 32 unmodified lines"
wait_for "line 44"
text f
wait_header gone.txt
text F
wait_header folds.txt
wait_for "⋯ 32 unmodified lines" "line 44"

step "a drag over a fold copies the hidden lines"
rm -f "$work/clip"
drag "line 4" "line 37"
poll "the clipboard lacks the lines of the fold" file_has "$work/clip" "line 4" "line 20" "line 36"

step "closing a fold clears the selection in it"
goto 4 "line 4"
text j
keys right
text jvj
wait_for "j/k extend"
keys left
wait_cursor "⋯ 32 unmodified lines"
wait_gone "j/k extend" "┃"

step ": stops at the last line, and takes only a number or \$, also from a paste"
text ":a5b"
wait_line "│ › 5 "
text 99999999999999999999
keys enter
wait_cursor last
text ":4$"
wait_line "│ › \$ "
text 2
wait_line "│ › 2 "
keys enter
wait_cursor "line 2"
text :
paste "(line 3)"
paste "\`38\`:"
wait_line "│ › 38 "
paste "folds.txt:37"
wait_line "│ › 37 "
keys escape
wait_gone "go to line"
wait_cursor "line 2"
text ":39"
wait_line "│ › 39 "
click "folds.txt  +3 -3"
wait_gone "go to line"
wait_cursor "line 2"

step ": from the file list goes to the code, and counts the old lines in a deleted file"
keys tab
goto 38 "line 38"
text j
wait_cursor "line 39"
text f
wait_header gone.txt
goto 2 two
goto 9 three

step "ctrl+f counts the matches as you type, also in a fold"
text F
wait_header folds.txt
keys ctrl+f
wait_for "Find in file…"
text "line 77"
wait_line "find line 77" " 1"
keys backspace
wait_line "find line 7" " 11"
text x
wait_line "find line 7x" "no matches"
keys backspace backspace
text 2
wait_line "find line 2" " 11"
wait_line "≈" " line 2 "
keys escape

step "in find, enter and down go to the next match, up to the previous one, around the ends"
keys ctrl+f
text "line 2"
keys enter
wait_cursor "line 2"
wait_line "find line 2" "1/11"
keys up
wait_cursor "line 29"
wait_line "find line 2" "11/11"
keys up
wait_cursor "line 28"
keys down
wait_cursor "line 29"
keys enter
wait_cursor "line 2"
wait_line "find line 2" "1/11"

step "a click moves the cursor while find is open, and find goes on from there"
click "line 10"
wait_cursor "line 10"
keys enter
wait_cursor "line 20"
wait_line "find line 2" "2/11"
keys escape
wait_gone "find line 2"
text j
wait_cursor "line 21"

step "find follows an edit of the agent and a click on another file"
keys ctrl+f
text "line 1"
wait_line "find line 1" " 11"
sed 's/^line 45$/line 1 again/' "$reading/folds.txt" > "$work/folds.new"
cp "$work/folds.new" "$reading/folds.txt"
wait_line "find line 1" "12"
click "D gone.txt"
wait_header gone.txt
wait_line "find line 1" "no matches"
keys escape
sed 's/^line 1 again$/line 45/' "$work/folds.new" > "$reading/folds.txt"
wait_line "M folds.txt" "+3 -3"

step "find ignores the case, unless you type a capital letter"
text ff
wait_header wide.txt
keys ctrl+f
text needle
wait_line "find needle" " 2"
keys ctrl+u
text Needle
wait_line "find Needle" "no matches"
keys escape

step "j steps over the other rows of a wrapped line"
goto 3 "    3 ▎ 中"
text j
wait_cursor end

step "find shows a pasted match behind wide characters"
text w
wait_for "wrap off"
wait_gone NEEDLE
goto 0
keys ctrl+f
paste "NEEDLE 尾\n"
keys enter
wait_cursor "NEEDLE 尾"
wait_line "find NEEDLE 尾" "1/2"
keys down
wait_cursor "NEEDLE 尾 new"
keys escape

step "the arrow keys scroll a cut line, and stop at its start"
text w
wait_for "wrap on"
wait_for "xaaaaaaaaaaaaaaaahalf"
keys right
wait_for "press w to turn off wrap and scroll sideways"
text w
wait_for "wrap off"
keys right
wait_line "…aaaaaaaaahalf"
keys left left left
wait_line " xaaaaaaaaaaaaaaaahalf"
keys right
wait_line "…aaaaaaaaahalf"
keys right
wait_line "…ahalf"
wait_line "… half"

step "the next file and w start at the left again, and find stops at both matches of a cut line"
text F
wait_header tab.go
wait_line " if x {"
keys right
wait_gone "if x {"
text w
wait_line " if x {"
wait_for "after the tab"
text w
wait_gone "after the tab"
keys ctrl+f
text after
keys enter
wait_cursor "return 1 // after"
wait_line "find after" "1/2"
keys enter
wait_cursor "after the tab"
wait_line "find after" "2/2"
keys ctrl+u
paste "\treturn 1" # with its tab, as from an editor
wait_line "find" " 2"
keys enter
wait_cursor "return 1"
keys escape

step "in an opened fold, the left arrow key scrolls back before it closes the fold"
text FF
wait_header folds.txt
goto 60 "line 60"
keys right
wait_gone "line 60" "collapse fold"
keys left
wait_cursor "line 60"
wait_for "← collapse fold"
keys left
wait_cursor "⋯ 33 unmodified lines"

step "a comment keeps its fold open, and the left arrow key says so"
goto 60 "line 60"
comment "in the fold"
keys left
wait_for "a comment keeps the fold open" "💬 in the fold"
text d
wait_gone "💬"
keys left
wait_cursor "⋯ 33 unmodified lines"

step "side by side, a fold opens and closes, and : and find reach into it"
resize 200 24
text "|"
wait_cursor "⋯ 33 unmodified lines"
wait_line "line 80" "last"
keys right
wait_cursor "line 44"
keys left
wait_cursor "⋯ 33 unmodified lines"
goto 60 "line 60"
keys left ctrl+f
text "line 70"
keys enter
wait_cursor "line 70"
wait_line "find line 70" "1/1"

step "side by side, find looks at both sides and scrolls both"
keys ctrl+u
text "line 40"
keys enter
wait_cursor "line 40" middle
keys ctrl+u
text middle
wait_line "find middle" "1/1"
keys escape
text fff
wait_header wide.txt
wait_gone NEEDLE
keys ctrl+f
text needle
keys enter
wait_cursor "NEEDLE 尾  " "NEEDLE 尾 new"
wait_line "find needle" "1/1"
keys escape
text "|"
resize 120 24

step ": and find work in all the files, and find stays open in another tab"
text 2
wait_for "Files (5)"
click folds.txt
wait_header folds.txt
goto 70 "line 70"
goto 999 last
keys ctrl+f
text "line 7"
keys enter
wait_cursor "line 7"
wait_line "find line 7" "1/11"
keys up
wait_cursor "line 79"
click "1 Changes"
wait_for "Changes (6)"
wait_line "find line 7" "no matches"
click "3 PR"
wait_for "no git remote"
keys ctrl+f
text line
wait_line "find line" "nothing to find here"
keys escape
quit
