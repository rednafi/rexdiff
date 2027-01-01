#!/bin/sh
# Section 7: how to change, find and delete the comments.
. "$(dirname "$0")/lib.sh"

# status_says TEXT checks the message that rexdiff gives to Rex.
status_says() { rex block call -s "$session" -b "$block" program_status | jq -e --arg t "$1" '.records[0].msg == $t' > /dev/null; }

notes=$work/notes
mkdir -p "$notes"
cd "$notes"
git init -q -b main
printf 'package a\n\nfunc A() int {\n\treturn 1\n}\n' > a.go
printf '# Title\n\nSome text.\n\n- one\n- two\n' > b.md
numbered line 1 9 > c.txt
git add . && git commit -qm first
git checkout -qb feat
echo "in a commit" > d.txt
git add . && git commit -qm "add d"
printf 'package a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n' > a.go
printf '# Title\n\nSome new text.\n\n- one\n- two\n' > b.md
{ echo first; numbered line 2 9; } > c.txt
cp a.go "$work/a.go"
cd "$root"
start "$notes" -config "$config"
resize 130 24
wait_for "Changes (3)" "x := 2"

step "e edits the comment under the cursor"
text "]"
comment one
text "e two"
keys enter
wait_for "💬 one two" "comment updated"

step "esc and an empty text leave the comment as it was, and the up arrow brings the canceled edit back"
text "e lost"
keys escape
wait_for "not saved: ↑ in an empty comment box" "💬 one two"
text e
keys ctrl+u
wait_for "enter save"
wait_gone "one two"
keys enter
wait_for "💬 one two"
text e
keys ctrl+u up enter
wait_for "💬 one two lost"

step "the up arrow brings back a deleted comment, on another file too"
text d
wait_for "comment deleted: ↑ in an empty comment box"
wait_gone "💬" "●"
text f
goto 3
text c
keys up enter
wait_header b.md
wait_for "💬 one two lost"
wait_line b.md "●1 +1 -1"

text d

step "each file shows the number of its comments, and each line its mark"
comment bee
text "F]"
comment aye
text jj
comment ax
wait_line "●" "return 1"
text "ff]"
comment cee
wait_line a.go "●2 +2 -1"
wait_line b.md "●1 +1 -1"
poll "rexdiff does not tell Rex the number of comments" status_says "4 unsent comments"

step "the keys move in the list of comments, enter goes to the comment, and l closes the list"
text l
wait_for "Comments (4)" "▶ a.go:4 (removed)  aye"
for move in "j a.go:5" "down b.md:3" "k a.go:5" "up a.go:4" "pagedown c.txt:1" "pageup a.go:4" "ctrl+d c.txt:1" "ctrl+u a.go:4"; do
	keys "${move% *}"
	wait_for "▶ ${move#* }"
done
text l
wait_gone "Comments ("
text ljj
keys enter
wait_header b.md
wait_cursor "Some new text"
wait_gone "Comments ("

step "in the list, a click or the wheel selects, a second click goes there, and one beside it closes the list"
text l
click "a.go:5  ax"
wait_for "▶ a.go:5  ax"
click "a.go:5  ax"
wait_header a.go
wait_cursor "return x"
text l
wheel 65 "Comments (4)" 2
wait_for "▶ b.md:3  bee"
mouse 0 3 20 M
mouse 0 3 20 m
wait_gone "Comments ("

step "an edit from the list returns to the list"
text "lje!"
keys enter
wait_for "Comments (4)" "▶ a.go:5  ax!"
text e
wait_for "enter save" "│ ax!"
keys escape
wait_for "Comments (4)" "▶ a.go:5  ax!"

step "d in the list deletes a comment, and the last one closes the list"
text d
wait_for "Comments (3)" "▶ b.md:3  bee"
keys pagedown
text d
wait_for "Comments (2)" "▶ b.md:3  bee"
text dd
wait_gone "Comments (" "💬" "●"

step "n and N go around at the ends, and scroll to the text of the comment"
comment low
goto 1
comment high
text nn
wait_cursor "package a"
goto 3 # with two comments, n and N go to the same one
comment middle
text N
wait_cursor "package a"
text nd
wait_gone "💬 middle"
goto 1
resize 130 9
wait_gone "💬 low"
text N
wait_cursor "return x"
wait_for "💬 low"
resize 130 24

step "with the focus on the file list, d keeps the comment and n goes to it"
keys tab
text d
wait_for "press tab to go to the code" "💬 low" "💬 high"
text nd
wait_gone "💬 high"
wait_for "💬 low"

step "of the comments on a line, e and d take the newest, or the one that a click picked"
text n
comment second
comment third
text d
wait_gone "💬 third"
wait_for "💬 low" "💬 second"
click "💬 low"
text "!"
keys enter
wait_for "💬 low!" "💬 second"
text "e?"
keys enter
wait_for "💬 low!?" "💬 second"
text d
wait_gone "💬 low!?"
wait_for "💬 second"
text d
wait_gone "💬"

step "e and d work on each line of a range"
goto 3
text vjjjcrange
keys enter
wait_for "💬 range"
text k
wait_cursor "x := 2"
text "e!"
keys enter
wait_for "💬 range!"
goto 3
text d
wait_gone "💬"

step "comments change side by side too"
resize 220 24
text "|"
wait_line "return 1" "x := 2"
goto 4
comment wide
click "💬 wide"
text "!"
keys enter
wait_for "💬 wide!"
text d
wait_gone "💬"
text "|"
resize 130 24

step "comments change in rendered Markdown too"
text fm
goto 6
comment listed
text "kne!"
keys enter
wait_for "• two" "💬 listed!"
text d
wait_gone "💬"

step "rendered Markdown shows a comment on a removed line"
text m
goto 1 "# Title"
text "]"
wait_cursor "Some text."
comment "why removed"
text m
wait_gone "# Title"
wait_for "💬 why removed"
text ld
wait_gone "💬"
text mF
wait_header a.go

step "a second click in a scrolled list opens the comment that it hits"
text ff
wait_header c.txt
for i in 2 3 4 5 6 7 8 9; do
	goto "$i" "line $i"
	comment "note $i"
	comment "more $i"
done
resize 130 22 # so that the list scrolls
text l
keys end
wait_for "▶ c.txt:9"
wait_gone "c.txt:2  note 2"
set -- $(at "c.txt:4  note 4")
press_at 0 "$1" "$2" 1
wait_for "▶ c.txt:4  note 4"
press_at 0 "$1" "$2" 1
wait_gone "Comments ("
wait_cursor "line 4"
resize 130 24
text y
wait_gone "💬"
text FF
wait_header a.go

step "a range shows its stale comment when the file ends before the range does"
goto 4
text vjjcrange
keys enter
wait_for "💬 range"
printf 'package a\n\nfunc A() int {\n}\n' > "$notes/a.go"
wait_gone "x := 2"
wait_for "💬 stale range"
cp "$work/a.go" "$notes/a.go"
wait_for "x := 2" "💬 range"
wait_gone stale
text y
wait_gone "💬"

step "a comment on the Files tab shows in the changes too"
text 2
wait_for "Files (4)"
goto 4
comment "on a file"
wait_line a.go "●1"
text 1
wait_for "Changes (3)" "💬 on a file"
wait_line a.go "●1"
text le
wait_for "│ on a file" "enter save"
keys escape
wait_for "▶ a.go:4  on a file"
text d
wait_gone "💬" "Comments ("

step "a comment on a commit shows only there"
text 1
goto 4
comment fix
text g
wait_for "commits · 1 over main"
keys enter
wait_for "Changes (1)" "in a commit"
text "]"
comment "on a commit"
wait_gone "💬 fix"
text u
wait_for "Changes (3)"
wait_gone "on a commit"
text l
wait_for "▶ a.go:4  fix" "e edit"
text j
wait_for "▶ d.txt:1  on a commit"
wait_gone "e edit"
text e
wait_for "the comment is on $(git -C "$notes" rev-parse --short=7 HEAD): press G to pick it"
text l
wait_for "▶ a.go:4  fix"
text j
wait_for "▶ d.txt:1  on a commit"
text d
wait_for "Comments (1)" "▶ a.go:4  fix"
keys escape
wait_gone "Comments ("

step "a comment stays on its line when the code above or below it changes"
{ cat "$work/a.go"; echo "// below"; } > "$notes/a.go"
wait_for "// below" "💬 fix"
{ echo "// above"; cat "$work/a.go"; } > "$notes/a.go"
wait_for "// above" "💬 fix"
wait_gone stale
text l
wait_for "▶ a.go:5  fix"
keys escape
cp "$work/a.go" "$notes/a.go"
wait_gone "// above" stale
wait_for "💬 fix"

step "the open list marks a comment that turns stale, also behind a long text"
goto 5
long_note="a long comment that a person types, and that goes on past the width of the list, up to its end"
text "c$long_note"
keys enter
wait_for "💬 a long comment" "●2"
text l
wait_for "Comments (2)" "▶ a.go:4  fix"
sed -e 's/x := 2/x := 3/' -e 's/return x/return 3/' "$work/a.go" > "$notes/a.go"
wait_line "a.go:4  fix" stale
wait_line "a.go:5  a long comment" stale
text jd
wait_for "Comments (1)"

step "e edits a stale comment, which is fresh again when its code is back"
wait_for "▶ a.go:4  fix  stale"
text "e it"
keys enter
wait_for "▶ a.go:4  fix it  stale"
keys escape
cp "$work/a.go" "$notes/a.go"
wait_gone "x := 3" stale
wait_for "💬 fix it"

step "a comment on code that changes while the box is open is stale"
goto 5
text c
wait_for "enter save"
printf 'package a\n\nfunc A() int {\n\tx := 2\n\treturn 3\n}\n' > "$notes/a.go"
text late
keys enter
wait_for "return 3" "💬 stale late" "💬 fix it"
goto 5
text d
wait_gone "💬 stale late"

step "the comments of a deleted file stay in the list, and e still edits them"
rm "$notes/a.go"
wait_line "D a.go" "●1"
wait_gone "💬"
text l
wait_for "▶ a.go:4  fix it  stale"
text e
wait_for "enter save" "│ fix it"
keys escape
wait_for "Comments (1)"
keys escape
wait_gone "Comments ("
cp "$work/a.go" "$notes/a.go"
wait_for "💬 fix it"

step "a commit of its line does not make a comment stale, and e in the list still edits it"
git -C "$notes" commit -qm "commit a" a.go
wait_for "Changes (2)"
text l
wait_for "▶ a.go:4  fix it"
wait_gone stale
text e
wait_for "Files (4)" "enter save" "│ fix it"
keys escape
wait_for "Comments (1)"
keys escape
wait_gone "Comments ("
git -C "$notes" reset -q HEAD~1
text 1
wait_for "Changes (3)"

step "enter on a comment of a file without changes opens the Files tab"
git -C "$notes" checkout -q a.go
wait_for "Changes (2)"
text l
wait_for "▶ a.go:4  fix it  stale"
keys enter
wait_for "Files (4)"
wait_header a.go
wait_cursor "return 1"

step "a comment follows its file to a new name"
text 1
cp "$work/a.go" "$notes/a.go"
git -C "$notes" mv a.go z.go
wait_for "a.go → z.go"
text l
wait_for "▶ z.go:4  fix it"
wait_gone stale
keys enter
wait_header "a.go → z.go"
wait_for "💬 fix it"
text d
wait_gone "💬"
quit
