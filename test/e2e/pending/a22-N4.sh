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

# N4: the watcher sums refs/heads but not the directories in it, so a base
# such as release/1 can move without a reload (vcs/watch.go, sumRefs).
step "a move of a base with a slash in its name shows"
start "$bugs" -config "$config"
resize 150 30
wait_for "no changes"
text B
wait_for "base branch for the branch scope"
text release
wait_for "▶ release/1"
keys enter
wait_for "vs release/1" "Changes (1)"
# The first check reports all, so wait for a change that the watcher sees.
echo x > "$bugs/x.txt"
wait_for "Changes (2)"
rm "$bugs/x.txt"
wait_for "Changes (1)"
in_bugs git update-ref refs/heads/release/1 feat
wait_for "Changes (0)" "no changes"
