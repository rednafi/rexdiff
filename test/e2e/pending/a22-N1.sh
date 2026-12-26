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

# N1: after a reload that takes d, the next one waits 20*d, up to 30 s
# (tui/reload.go, maxReloadPause). So after a checkout that changes many
# files, one edit takes up to 30 s to show.
step "a big change does not hold back the next reload"
in_bugs sh -c 'git checkout -b big; mkdir many; i=0; while [ $i -lt 2000 ]; do echo $i > many/$i.txt; i=$((i + 1)); done; git add .; git commit -m big; git checkout feat'
start "$bugs" -config "$config" -scope branch
resize 150 30
wait_for "vs main" "Changes (1)"
in_bugs git checkout big
wait_seconds=60
wait_for "Changes (2001)"
wait_seconds=8
echo edit > "$bugs/zz.txt"
wait_for "Changes (2002)"
text r
wait_for "Changes (2002)"
in_bugs sh -c 'rm zz.txt; git checkout feat'
text r
wait_for "Changes (1)"
text u
wait_for "no changes"
