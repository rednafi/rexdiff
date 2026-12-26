#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N1: rexdiff reads the default branch only when it opens. If the repository
# had no commit then, the branch scope compares with HEAD until rexdiff closes.
step "the branch scope finds main after the first commit"
born=$work/born
git init -q -b main "$born"
echo one > "$born/one.txt"
start "$born"
resize 150 30
wait_for "Changes (1)" "one.txt"
git -C "$born" add .
git -C "$born" commit -qm one
git -C "$born" checkout -qb feat
echo two > "$born/two.txt"
git -C "$born" add .
git -C "$born" commit -qm two
wait_for "Changes (0)"
text b
wait_for "vs main" "Changes (1)" "A two.txt"
quit
