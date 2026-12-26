#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N4: g shows the picked commit again after the agent amended or rebased it.
# Nothing says that the commit is no longer on the branch.
step "g opens the list if the picked commit is no longer on the branch"
amended=$work/amended
mkdir "$amended"
git -C "$amended" init -q -b main
git -C "$amended" commit -q --allow-empty -m root
git -C "$amended" checkout -qb feat
echo old > "$amended/f.txt"
git -C "$amended" add -A
git -C "$amended" commit -qm "before"
start "$amended" -config "$config"
resize 150 30
wait_for "no changes"
text g
wait_line "▶" before
keys enter
wait_for "Changes (1)" "▎ old"
text u
wait_for "no changes"
echo new > "$amended/f.txt"
git -C "$amended" commit -q -a --amend -m "after the amend"
wait_for "no changes"
text g
wait_for "commits · 1 over main" "after the amend"
quit
