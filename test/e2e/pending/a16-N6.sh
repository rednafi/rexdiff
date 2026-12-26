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

# N6: Enter on a folder does nothing and says nothing.
step "enter opens a folder"
click_row "▾ out/"
until_screen listed "▸ out/"
keys enter
until_screen listed "▾ out/"
quit
