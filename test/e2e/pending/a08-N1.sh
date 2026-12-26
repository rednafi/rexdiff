#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N1: rexdiff reads the default base once, at the start. In a repository
# without a commit the base is HEAD, and it stays HEAD. So b never shows the
# commits of the branch that the agent makes, until rexdiff restarts.
step "b finds the base branch that the first commit made"
young=$work/young
mkdir "$young"
git -C "$young" init -q -b main
echo a > "$young/a.txt"
start "$young" -config "$config"
resize 150 30
wait_for "Changes (1)" "A a.txt"
git -C "$young" add -A
git -C "$young" commit -qm root
git -C "$young" checkout -qb feat
echo b > "$young/b.txt"
git -C "$young" add -A
git -C "$young" commit -qm "add b"
wait_for "no changes"
text b
wait_for "vs main ▾" "Changes (1)" "A b.txt"
quit
