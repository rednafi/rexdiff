#!/bin/sh
. "$(dirname "$0")/../lib.sh"

bugs=$work/bugs
mkdir -p "$bugs/d"
cd "$bugs"
git init -q -b main
for i in 1 2 3 4 5; do numbered "file $i line" 1 9 > "f$i.txt"; done
echo one > d/one.txt
echo two > d/two.txt
echo 'out/' > .gitignore
git add . && git commit -qm first
git branch release/1
git checkout -qb feat
echo feat > feat.txt
git add . && git commit -qm "add feat"
cd "$root"

# N5: the Files tab takes its marks from the Changes tab, which does not
# reload while the Files tab shows (tui/reload.go, reloadIfDue).
step "the Files tab marks a closed directory with a change"
start "$bugs" -config "$config"
resize 150 30
wait_for "no changes"
text 2
wait_for "▸ d/"
echo more >> "$bugs/d/one.txt"
wait_line "▸ d/" "•"
quit
