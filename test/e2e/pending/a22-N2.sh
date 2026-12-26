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

# N2: a comment is tied to the path only, so after a rename the diff of the
# file does not show it, and a jump to it shows another file.
step "a comment stays in the diff when its file gets another name"
start "$bugs" -config "$config"
resize 150 30
wait_for "no changes"
in_bugs sh -c 'sed "s/line 5/line five/" f5.txt > f.new; mv f.new f5.txt'
wait_for "Changes (1)" "line five"
text "]jc"
text "keep me"
keys enter
wait_for "💬 keep me"
in_bugs git mv f5.txt g5.txt
wait_for "R f5.txt → g5.txt" "line five"
wait_for "💬 keep me"
text q
wait_for "1 unsent comment will be lost"
text Q
poll "Q does not quit" stopped
in_bugs git reset --hard
