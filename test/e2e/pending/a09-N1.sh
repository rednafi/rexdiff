#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# commit BRANCH DAY FILE SUBJECT [FROM] prints a commit for git
# fast-import. The day sets the order of the branches.
commit() {
	printf 'commit refs/heads/%s\ncommitter t <t@t> %d +0000\ndata <<E\n%s\nE\n' "$1" $((1700000000 + $2 * 86400)) "$4"
	if [ -n "${5:-}" ]; then printf 'from %s\n' "$5"; fi
	printf 'M 644 inline %s\ndata <<E\n%s\nE\n\n' "$3" "$3"
}

stale=$work/stale
mkdir -p "$stale"
git -C "$stale" init -q -b main
{
	commit main 1 root.txt "root commit"
	commit topic 2 theirs.txt "work of others" refs/heads/main
	printf 'reset refs/remotes/origin/main\nfrom refs/heads/topic\n\n'
	commit topic 3 mine.txt "a subject of seventy characters, which is a usual length for a subject"
	commit topic 4 more.txt "a short one"
	commit pages 5 index.html "a branch with its own root"
} | git -C "$stale" fast-import --quiet
git -C "$stale" symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
git -C "$stale" symbolic-ref HEAD refs/heads/topic
git -C "$stale" reset -q --hard
base_box="base branch for the branch scope"

# BUG 1

# N1: the list shows origin/main in place of the local main, and the cursor
# is on it. But Enter takes the typed text, which is the local main. So the
# diff has the work of others.
step "the typed name of a branch picks the row under the cursor"
start "$stale" -config "$config" -scope branch
resize 120 30
wait_for "vs origin/main" "Changes (2)"
text B
wait_for "$base_box"
text main
wait_cursor "origin/main"
keys enter
wait_gone "$base_box"
wait_for "vs origin/main" "Changes (2)"
quit

# BUG 2
