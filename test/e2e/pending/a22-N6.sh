#!/bin/sh
. "$(dirname "$0")/../lib.sh"

in_bugs() { (cd "$bugs" && "$@") > /dev/null 2>&1 || true; }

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

# N6: the watcher compares only the files that git lists, so a new ignored
# directory, such as node_modules, shows only after another change or r
# (vcs/watch.go, Changed).
step "the Files tab shows a new ignored directory"
start "$bugs" -config "$config"
resize 150 30
wait_for "no changes"
text 2
wait_for "▸ d/"
in_bugs sh -c 'mkdir out; echo 1 > out/one.bin'
wait_for "▸ out/"
