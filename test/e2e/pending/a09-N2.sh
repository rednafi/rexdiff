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

# N2: a base with no common commit is saved. The header names it, but the
# diff stays the one against the old base.
step "a base without a merge base does not show the diff of the old base"
start "$stale" -config "$config" -scope branch
resize 120 30
wait_for "vs origin/main" "Changes (2)"
text B
wait_for "$base_box"
text pages
wait_cursor pages
keys enter
wait_for "no merge base with pages"
until_screen eval '! shows "vs pages" "Changes (2)"'
quit

# BUG 3
