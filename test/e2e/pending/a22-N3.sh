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

# N3: when the shown file leaves the list, onChanges sets the index to -1, so
# the first file shows, not the neighbor (tui/reload.go, onChanges).
step "when the shown file leaves the list, the next file shows"
in_bugs sh -c 'for i in 1 2 3 4 5; do echo more >> f$i.txt; done'
start "$bugs" -config "$config"
resize 150 30
wait_for "Changes (5)"
text fff
wait_header f4.txt
in_bugs git commit -m "f4 is good" f4.txt
wait_for "Changes (4)"
wait_header f5.txt
in_bugs git checkout .
wait_for "no changes"
