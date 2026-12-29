#!/bin/sh
# Section 9: the tab with all the files.
. "$(dirname "$0")/lib.sh"

# tree prints the rows of the file list on the right, without the title.
tree() {
	printf '%s\n' "$screen" | sed -n 's/.*│//p' | sed -e 1d -e 's/▎/ /' -e 's/  *•/ •/' -e 's/^ //' -e 's/ *$//' | grep .
}

# tree_is ROW|ROW... checks each row of the file list. Two spaces indent a row.
tree_is() { [ "$(tree | command paste -sd '|' -)" = "$1" ]; }

# settle waits for two watcher checks. The first one starts to watch a folder
# or a file that just opened.
settle() {
	checks=$(grep -c "msg=watch" "$work/log")
	poll "the watcher does not run" eval '[ "$(grep -c "msg=watch" "$work/log")" -ge $((checks + 2)) ]'
}

files=$work/files
mkdir -p "$files/src/deep/er" "$files/docs/only" "$files/out/sub"
cd "$files"
git init -q -b main
printf 'out/\n' > .gitignore
numbered line 1 100 > long.txt
numbered row 1 100 > Big.txt
printf '# Title\n\nSome **bold** text.\n\nLast [link](https://example.com/files).\n' > notes.md
{ printf '%300s' '' | tr ' ' w; echo " far end"; } > wide.txt
printf 'package src\n' > src/app.go
echo one > src/deep/er/one.go
echo two > src/deep/er/two.go
echo guide > docs/only/guide.txt
printf 'a\000b' > data.bin
: > empty.txt
numbered l 1 50001 > huge.txt
echo secret > secret.txt
ln -s src/app.go linked.go
ln -s src folderlink
ln -s missing broken
echo log > out/build.log
echo object > out/sub/a.o
git add . && git commit -qm first
echo three > src/deep/er/two.go
sed -e 's/^row 40$/row forty/' -e 's/^row 80$/row eighty/' Big.txt > "$work/big" && cp "$work/big" Big.txt
chmod 000 secret.txt
cd "$root"

step "2 shows a tree: folders first and closed, a dot on a folder with changes"
start "$files" -config "$config"
resize 150 30
wait_for "Changes (2)" "two.go"
text 2
wait_for "Files (16)"
top_files=".gitignore|  Big.txt|  broken|  data.bin|  empty.txt|  folderlink|  huge.txt|  linked.go|  long.txt|  notes.md|  secret.txt|  wide.txt"
until_screen tree_is "  docs/only/guide.txt|▸ out/|▸ src/ •|  $top_files"
wait_header docs/only/guide.txt

step "Enter, the right and left arrow keys, and a click, open and close a folder"
keys tab
text jj
keys enter
until_screen listed app.go
keys enter
until_screen unlisted app.go
keys right
until_screen tree_is "  docs/only/guide.txt|▸ out/|▾ src/|  ▸ deep/er/ •|    app.go|  $top_files"
keys left
until_screen unlisted app.go
click_row "▸ src/"
click_row "▸ deep/er/"
open_file two.go src/deep/er/two.go
wait_cursor three
# The open file stays if its folder closes.
click_row "▾ src/"
until_screen unlisted two.go
wait_header src/deep/er/two.go

step "an ignored folder opens too, shows its new files, and keeps the open file when it closes"
click_row "▸ out/"
wait_for "Files (17)"
click_row "▸ sub/"
until_screen tree_is "  docs/only/guide.txt|▾ out/|  ▾ sub/|      a.o|    build.log|▸ src/ •|  $top_files"
open_file build.log out/build.log
open_file a.o out/sub/a.o
wait_cursor object
settle
click_row "▾ sub/"
until_screen unlisted a.o
settle
wait_header out/sub/a.o
for name in long.txt Big.txt; do
	settle
	open_file "$name"
	echo more > "$files/out/after-$name.log" # right after the click
	until_screen listed "after-$name.log"
done
click_row "▾ out/"
until_screen unlisted build.log

step "f and F go to the next and previous file, and skip a closed folder"
open_file .gitignore
text F
wait_header docs/only/guide.txt
text ff
wait_header Big.txt

step "1 and 2 go back to the same place"
text 1
wait_for "Changes (2)"
open_file Big.txt "Big.txt  +2 -2"
keys tab
text "]]"
wait_cursor "row 80"
text 2
open_file long.txt
keys tab
goto 70 "line 70"
text 1
wait_header "Big.txt  +2 -2"
wait_cursor "row 80"
text 2
wait_header long.txt
wait_cursor "line 70"

step "a comment on a file without changes shows only in Files, and y copies it"
goto 7 "line 7"
text vjc
text "file note"
keys enter
wait_for "💬 file note"
wait_line "│" long.txt "●1"
text 1
wait_for "Changes (2)" "Big.txt  +2 -2"
wait_gone "●1"
text l
wait_for "long.txt:7-8  file note"
keys enter
wait_header long.txt
wait_for "💬 file note"
text y
wait_for "copied 1 comment"
poll "the clipboard has no review" file_is "$work/clip" "$(printf 'long.txt:7-8\n line 7\n line 8\nfile note')"

step "a file without text shows a note, c has no line there, and e still opens it"
open_file data.bin
wait_for "binary file · no line comments"
keys tab
text c
wait_for "no line to comment on here"
keys ctrl+f
wait_for "nothing to find here"
keys escape
wait_gone "nothing to find here"
open_file huge.txt
wait_for "file too large to show"
text e
poll "the editor does not open huge.txt" file_has "$work/edited" "$files/huge.txt"
open_file empty.txt
wait_for "empty file"
open_file secret.txt
wait_for "could not read this file"

step "a link shows its file, and a link to nothing or to a folder says so"
open_file linked.go
wait_cursor "package src"
open_file folderlink
wait_for "could not read this file"
open_file broken
wait_for "could not read this file"
noticed write_file "$files/missing" found
wait_cursor found
rm "$files/missing"
wait_for "could not read this file"

step "a file that changes shows its new text, and the cursor stays"
open_file long.txt
keys tab
goto 20 "line 20"
sed 's/^line 19$/line nineteen/' "$files/long.txt" > "$work/long19" && cp "$work/long19" "$files/long.txt"
wait_for "line nineteen"
wait_cursor "line 20"

step "new, renamed and deleted files change the tree"
comment "kept note"
echo new > "$files/Added.txt"
until_screen listed Added.txt
wait_header long.txt
wait_cursor "line 20"
mv "$files/long.txt" "$files/moved.txt"
until_screen eval 'unlisted long.txt && listed moved.txt'
wait_gone "line 20" # the open file is gone, so another one shows

step "a comment follows a rename, and comes back with the old name"
open_file moved.txt
wait_line moved.txt "●1"
mv "$files/moved.txt" "$files/long.txt"
open_file long.txt
wait_line long.txt "●1"
keys tab
text n
wait_for "💬 kept note"
text d
wait_gone "💬"
quit

step "the list of a large repository scrolls to its end"
many=$work/many
mkdir "$many"
git init -q -b main "$many"
(cd "$many" && awk 'BEGIN { for (i = 1; i <= 3000; i++) { f = sprintf("f%04d.txt", i); print "text", i > f; close(f) } }' && git add . && git commit -qm many)
start "$many" -config "$config"
resize 150 30
text 2
wait_for "Files (3000)" f0001.txt
keys tab end
wait_header f3000.txt
wait_cursor "text 3000"
until_screen listed f2990.txt
click_row f2990.txt
wait_header f2990.txt
keys home
wait_header f0001.txt
until_screen unlisted f2990.txt
quit

# Here the top has only folders: an ignored one, and a repository of its own,
# such as a worktree of an agent.
folders=$work/folders
mkdir -p "$folders/bin" "$folders/src" "$folders/nested"
git init -q -b main "$folders"
cd "$folders"
mkdir -p .git/info
echo bin/ > .git/info/exclude
echo object > bin/a.o
echo a > src/a.txt
git add . && git commit -qm first
git init -q -b main nested
(cd nested && echo inner > inner.txt && git add . && git commit -qm inner)
cd "$root"

step "a folder at the top does not open as a file"
start "$folders" -config "$config"
resize 150 30
text 2
wait_for "▸ bin/" "▸ nested/"
settle
wait_gone "could not read this file"

step "a repository in the repository opens, and shows its files"
click_row "▸ nested/"
until_screen listed inner.txt
quit
