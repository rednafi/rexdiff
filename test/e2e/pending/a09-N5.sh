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

# N5: Page Down does nothing in the list of branches.
step "page down moves in the list of branches"
start "$stale" -config "$config"
resize 120 30
wait_for "no changes"
text B
wait_cursor "origin/main"
keys pagedown
until_screen lacks "▶ origin/main"
keys escape
wait_gone "$base_box"
quit
