#!/bin/sh
. "$(dirname "$0")/../lib.sh"

odd=$work/odd
mkdir -p "$odd/out/sub"
cd "$odd"
git init -q -b main
echo out/ > .gitignore
echo log > out/build.log
echo object > out/sub/a.o
echo object > out/sub/b.o
echo a > a.txt
numbered l 1 50001 > huge.txt
git add . && git commit -qm first
cd "$root"
start "$odd" -config "$config"
resize 150 30
text 2
click_row "▸ out/"
click_row "▸ sub/"

# N5: e does not open a file that is too large to show, although it does in
# Changes. The same is true for a binary file.
step "e opens a file that is too large to show"
open_file huge.txt
wait_for "file too large to show"
text e
poll "the editor does not open huge.txt" file_has "$work/edited" "$odd/huge.txt"
