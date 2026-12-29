#!/bin/sh
# Sections 3 and 12: the editors that e and E open.
. "$(dirname "$0")/lib.sh"

# start_editors VARIABLES DIR FLAGS... starts rexdiff with the fake editors. The
# files of E go to $work/tmp.
start_editors() {
	variables=$1
	shift
	start_env "TMPDIR=$work/tmp PATH=$work/editors:\$PATH $variables" "$@"
}

# The fake editors are in $work/editors. Each one writes its name and its
# arguments to $work/ran.
ed=$work/ed

# fake NAME makes a fake editor from the script on stdin.
fake() {
	{
		echo '#!/bin/sh'
		echo "echo \"\${0##*/} \$*\" | sed 's#$work/tmp/rexdiff-diff-[0-9]*#TMP#g' > '$work/ran'"
		cat
	} > "$work/editors/$1"
	chmod +x "$work/editors/$1"
}

# attach puts the block of start back in the window, below the agent. Rex
# opens a pane only beside a block that is in a window.
attach() {
	rex api call -s "$session" session.move_block "{\"session_id\": \"$session_id\", \"block_id\": \"$block\",
		\"anchor_block_id\": \"$agent\", \"direction\": \"vertical\"}" > /dev/null
}

# ran COMMAND waits until an editor ran as COMMAND, and forgets it.
ran() {
	poll "the editor does not run as: $1" file_is "$work/ran" "$1"
	rm "$work/ran"
}

mkdir -p "$ed/dir" "$work/editors" "$work/tmp"
cd "$ed"
git init -q -b main
printf 'package a\n\nfunc A() int {\n\treturn 1\n}\n' > a.go
printf 'bye\n' > gone.txt
numbered line 1 9 > old.txt
numbered same 1 9 > same.txt
printf 'bin\000one\n' > data.bin
printf '# Title\n\nSome text.\n' > doc.md
echo a > "it's \$(touch pwned).txt"
git add . && git commit -qm first
printf 'package b\n\nvar B = 2\n' > b.go
git add . && git commit -qm "add b"
printf 'package a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n' > a.go
printf 'package b\n\nvar B = 3\n' > b.go
git rm -q gone.txt
git mv old.txt dir/new.txt && echo "line 10" >> dir/new.txt
printf 'bin\000two\n' > data.bin
printf '# Title\n\nSome **new** text.\n' > doc.md
echo b > "it's \$(touch pwned).txt"
git config core.editor "wrong core.editor"
cd "$root"
for name in setting visual code zed goland wrong; do fake "$name" < /dev/null; done
fake sides << E
cat "\$1" > "$work/old"
cat "\$2" > "$work/new"
E
fake nvim << 'E'
for a; do [ ! -f "$a" ] || file=$a; done # the last one
echo "editing ${file##*/}"
read -r line
echo "$line" >> "$file"
E
fake broken << 'E'
echo "starting" >&2
echo "no display" >&2
exit 3
E
fake late << E
until [ -e "$work/save" ]; do [ -d "$work" ] && sleep 0.05 || exit; done
echo saved > "$work/saved"
E

step "the settings editor and diff_editor win over the variables"
start_editors "VISUAL=wrong EDITOR=wrong" "$ed" \
	-config '{"editor": "setting {line} {file}", "diff_editor": "sides {old} {new} {line}"}'
resize 150 30
wait_for "Changes (7)"
open_file a.go
goto 5 "return x"
text e
ran "setting 5 $ed/a.go"
text E
ran "sides TMP/old/a.go $ed/a.go 5"
file_is "$work/old" "$(git -C "$ed" show HEAD:a.go)" || fail "the old side is not the text of HEAD"

step "e and E open a renamed file, and a name with shell characters"
open_file new.txt "old.txt → dir/new.txt"
goto 10 "line 10"
text e
ran "setting 10 $ed/dir/new.txt"
text E
ran "sides TMP/old/old.txt $ed/dir/new.txt 10"
open_file "it's" "it's \$(touch pwned).txt"
text e
ran "setting 1 $ed/it's \$(touch pwned).txt"
text E
ran "sides TMP/old/it's \$(touch pwned).txt $ed/it's \$(touch pwned).txt 1"

step "e does not open a deleted file or a link to a folder, and E no binary file, but each opens what it can"
noticed ln -s dir "$ed/link"
open_file link
text e
wait_for "link is not a file"
rm "$ed/link"
wait_for "Changes (7)"
open_file gone.txt
text e
wait_for "gone.txt is gone"
text E
ran "sides TMP/old/gone.txt TMP/new/gone.txt 1"
file_is "$work/old" bye && file_is "$work/new" "" || fail "E does not show the deleted text"
open_file data.bin
text E
wait_for "no diff to open: binary file"
text e
ran "setting 1 $ed/data.bin"

step "e and E open rendered Markdown at the line of the source"
open_file doc.md
text m
wait_for "Some new text."
goto 3 "Some new text."
text e
ran "setting 3 $ed/doc.md"
text E
ran "sides TMP/old/doc.md $ed/doc.md 3"
text m
wait_for "**new**"

step "e on a comment edits it, and not the file"
open_file a.go
goto 5 "return x"
text v
wait_for "esc clear"
text e
wait_for "esc clears the selection first"
keys escape
comment "note"
text e
wait_for "enter save"
text d
keys enter
wait_for "💬 noted"
text E
ran "sides TMP/old/a.go $ed/a.go 5"
text d
wait_gone "💬"

step "e opens a file of the Files tab, E has no diff there"
text 2
wait_for "Files (7)"
open_file same.txt
goto 7 "same 7"
text E
wait_for "no diff here to open"
text e
ran "setting 7 $ed/same.txt"

step "with a picked commit, E shows the text of the commit, and e opens its line in the working tree"
cp "$ed/b.go" "$work/b.go"
printf 'package b\n\n// one\n// two\nvar B = 2\n' > "$ed/b.go"
text g
wait_for "add b"
keys enter
wait_for "Changes (1)" "var B = 2"
text E
ran "sides TMP/old/b.go TMP/new/b.go 1"
file_is "$work/new" "$(git -C "$ed" show HEAD:b.go)" || fail "the new side is not the text of the commit"
goto 3 "var B = 2"
text e
ran "setting 5 $ed/b.go"
cp "$work/b.go" "$ed/b.go"
quit

step "e and E use \$VISUAL before \$EDITOR"
start_editors "VISUAL='visual --wait' EDITOR=wrong" "$ed"
resize 150 30
wait_for "Changes (7)"
open_file a.go
goto 4 "x := 2"
text e
ran "visual --wait +4 $ed/a.go"
quit

step "\$EDITOR in the terminal takes the screen if Rex has no place for a pane"
start_editors "EDITOR=nvim" "$ed"
resize 150 30
wait_for "Changes (7)"
open_file a.go
goto 4 "x := 2"
text e
editing() { shows "editing a.go" && lacks "1 Changes"; }
in_editor() { capture; editing; }
poll "the editor does not take the screen" in_editor
ran "nvim +4 $ed/a.go"
text "from the editor"
keys enter
wait_for "edited a.go" # the message can fade before the reload
wait_for "from the editor" "a.go  +3 -1"
open_file b.go # the mouse works again
quit

step "e and E use core.editor, with the arguments of each editor"
start_editors "EDITOR=" "$ed"
resize 150 30
wait_for "Changes (7)"
open_file a.go
goto 4 "x := 2"
both="TMP/old/a.go $ed/a.go"
while IFS='|' read -r editor e E; do
	git -C "$ed" config core.editor "$editor"
	text e
	ran "$editor $e"
	text E
	ran "$editor $E"
done << E
code --wait|-g $ed/a.go:4|--diff $both
zed|$ed/a.go:4|--diff $both
goland|--line 4 $ed/a.go|diff $both
E

step "e and E say why no editor opens"
git -C "$ed" config core.editor "missing -x"
text e
wait_for "missing is not installed"
git -C "$ed" config core.editor "broken --wait"
text e
wait_for "editor failed: no display: exit status 3"
git -C "$ed" config core.editor broken
text e
wait_for "editor stopped: exit status 3"
text E
wait_for 'cannot open a diff in broken: set "diff_editor" in rexdiff.lua'
git -C "$ed" config --unset core.editor
text e
wait_for 'no editor: set "editor" in rexdiff.lua, $EDITOR, or git'"'"'s core.editor'
rm -f "$work/ran"

step "an editor in its own window stays open after q"
git -C "$ed" config core.editor "late --wait"
text e
ran "late --wait +4 $ed/a.go"
quit
touch "$work/save"
poll "q stops the editor" file_is "$work/saved" saved

# editor_at PLACE checks that the focus is on a new block at PLACE of rexdiff.
editor_at() {
	rex api call -s "$session" session.view '{}' | jq -e --arg b "$block" --arg place "$1" '
		.windows[] | .focused_block_id as $e | select($e != $b)
		| (.layers[] | select(.kind == "tiled").layout) as $tiled
		| [$b, $e | . as $id | first($tiled | .. | objects | select(.block_id? == $id).rect)] as [$r, $n]
		| if $place == "right" then $n[0] > $r[0] and $n[1] == $r[1]
		elif $place == "down" then $n[0] == $r[0] and $n[1] > $r[1]
		else any(.layers[]; .kind == "floating" and .layout.block_id == $e) end' > /dev/null
}
back() { [ "$(focused)" = "$block" ]; }
# In a window, Rex sets the size of the block, so do not wait for a whole frame.
edited() { capture; shows "typed at $place"; }

step "editor_placement opens the editor on the right, below or in a layer"
for place in right down float; do
	start_editors "EDITOR=nvim" "$ed" -config "{\"editor_placement\": \"$place\"}"
	resize 150 30
	wait_for "Changes (7)"
	open_file a.go
	goto 4 "x := 2"
	attach
	rex focus -s "$session" "$block"
	text E
	ran "nvim -d TMP/old/a.go $ed/a.go -c wincmd w | 4"
	poll "the editor is not at $place" editor_at "$place"
	echo "typed at $place" | rex send -s "$session" -b "$(focused)"
	poll "the edit does not show" edited
	poll "the focus does not come back" back
	quit
	rex block close -s "$session" "$block" > /dev/null
done
