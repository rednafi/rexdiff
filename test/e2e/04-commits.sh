#!/bin/sh
# Section 4: the lists of B and G, the base branch and the commits.
. "$(dirname "$0")/lib.sh"

# commit BRANCH DAY FILE SUBJECT [FROM [MERGE]] prints a commit for git
# fast-import. The day sets the order of the branches.
commit() {
	printf 'commit refs/heads/%s\ncommitter t <t@t> %d +0000\ndata <<E\n%s\nE\n' "$1" $((1700000000 + $2 * 86400)) "$4"
	if [ -n "${5:-}" ]; then printf 'from %s\n' "$5"; fi
	if [ -n "${6:-}" ]; then printf 'merge %s\n' "$6"; fi
	printf 'M 644 inline %s\ndata <<E\n%s\nE\n\n' "$3" "$3"
}

picks=$work/picks
mkdir -p "$picks"
cd "$picks"
git init -q -b main
{
	commit main 1 root.txt "root commit"
	printf 'reset refs/tags/old\nfrom refs/heads/main\n\n'
	commit main 2 two.txt second
	printf 'tag v1.0\nfrom refs/heads/main\ntagger t <t@t> 1700000000 +0000\ndata 3\none\n'
	printf 'reset refs/remotes/origin/trunk\nfrom refs/heads/main\n\n'
	commit older 3 older.txt "on older" refs/heads/main
	commit main 4 three.txt third
	commit newer 6 newer.txt "on newer" refs/heads/main
	commit topic 5 f1.txt "topic one" refs/heads/main
	commit topic 7 newer.txt "merge newer" "" refs/heads/newer
	commit topic 8 f2.txt "topic two"
} | git fast-import --quiet
git symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/trunk
git remote add origin https://github.com/o/r.git
git checkout -q topic
echo dirty > dirty.txt
cd "$root"
base_box="base branch for the branch scope"

step "B lists the PR base, the default branch, then the newest branches"
start "$picks" -config "$config"
resize 120 30
wait_for "Changes (1)" "dirty.txt"
text 3
wait_for "Add b #7"
text 1
wait_for "Changes (1)"
text B
wait_line "main" "pr base"
wait_line "▶ origin/trunk" "default current" # the cursor starts on the base of now
until_screen in_order "  main " "origin/trunk" "  topic " "  newer " "  older "

step "in the base picker, letters filter the list and Esc keeps the base"
text old
wait_cursor older
wait_gone "origin/trunk"
text jk
wait_for "› oldjk" "no matches"
keys escape
wait_gone "$base_box"
wait_for "Changes (1)"
text b
wait_for "vs origin/trunk" "Changes (5)"

step "the arrow keys, the page keys and the wheel pick a base in the list"
text B
wait_cursor "origin/trunk"
keys pagedown
wait_cursor older
keys pageup
wait_cursor main
keys down
keys down
wait_cursor topic
wheel 65 "$base_box" 1
wait_cursor newer
wheel 64 "$base_box" 2
wait_cursor "origin/trunk"
keys down down
wait_cursor newer
keys enter
wait_for "vs newer" "Changes (3)"

step "a click moves in the list, a second click picks, a click outside closes"
click "vs newer"
wait_line "▶ newer " current
click "  older "
wait_cursor older
click "▶ older"
wait_gone "$base_box"
wait_for "vs older" "Changes (5)"
click "vs older"
wait_for "$base_box"
mouse 0 2 28 M
mouse 0 2 28 m
wait_gone "$base_box"
wait_for "vs older"

step "B takes a typed tag before a branch that it matches, and HEAD~1"
text B
wait_for "$base_box"
text old
wait_cursor older
keys enter
wait_for "vs old ▾" "Changes (6)" "two.txt"
text B
wait_for "$base_box"
text HEAD~1
keys enter
wait_for "vs HEAD~1" "Changes (2)" "f2.txt"

step "an unknown ref, or a branch that is deleted while the list is open, keeps the base"
text B
wait_for "$base_box"
text nosuch
keys enter
wait_for "no such ref: nosuch" "vs HEAD~1" "Changes (2)"
git -C "$picks" branch doomed older
text B
wait_for "$base_box" doomed
text doom
wait_cursor doomed
git -C "$picks" branch -qD doomed
keys enter
wait_for "no such ref: doomed" "vs HEAD~1" "Changes (2)"

step "G shows a merge as one commit, against its first parent"
text B
wait_for "$base_box"
text trunk
keys enter
wait_for "vs origin/trunk"
text G
wait_for "commits · 4 over origin/trunk" "enter open · esc cancel"
until_screen in_order "▶ " "merge newer" "topic one" third
lacks "on newer" || fail "the list has a commit of the merged branch"
text j
wait_cursor "merge newer"
keys enter
wait_for "Changes (1)" "A newer.txt"

step "v in the commit list selects a range, in both directions"
text G
wait_cursor "merge newer"
text v
wait_line "merge newer" "range start"
text j
wait_for "enter open 2 · esc clear"
wait_cursor "topic one"
text kk
wait_cursor "topic two"
wait_for "enter open 2"
keys enter
wait_for "Changes (2)" "A f2.txt" "A newer.txt"
newest=$(git -C "$picks" rev-parse topic | cut -c 1-7)
merge=$(git -C "$picks" rev-parse topic~1 | cut -c 1-7)
wait_for "$merge..$newest"

step "G opens at the picked range, Esc clears it, then closes the list"
text G
wait_cursor "topic two"
wait_line "merge newer" "range start"
keys escape
wait_gone "range start"
wait_for "esc cancel"
keys escape
wait_gone "commits · 4 over"
wait_for "$merge..$newest" "Changes (2)"

step "g goes back to the picked commits without the list"
text u
wait_for "Changes (1)" "dirty.txt"
text g
wait_for "$merge..$newest" "Changes (2)"

step "in the commit list, a click after v ends the range"
click "$merge..$newest"
wait_line "merge newer" "range start"
text v
wait_line "▶ " "topic two" "range start"
click third
wait_cursor third
wait_for "enter open 4"
click third
wait_for "Changes (4)" "A three.txt" "A f1.txt"

step "a commit that arrives later is in the list, and the picked one keeps the cursor"
text G
wait_cursor "topic two"
keys escape
wait_gone "range start"
keys enter
wait_for "Changes (1)" "A f2.txt"
git -C "$picks" commit -q --allow-empty -m "came later"
text G
wait_for "commits · 5 over" "came later"
wait_cursor "topic two"
keys escape
wait_gone "commits · 5 over"

step "with no commits over the base, G lists the last ones, and a root commit opens"
text B
wait_for "$base_box"
text HEAD
keys enter
wait_for "vs HEAD" "Changes (1)" "dirty.txt"
text G
wait_for "commits · last 50" "root commit"
keys pagedown
wait_cursor "root commit"
keys enter
wait_for "Changes (1)" "A root.txt"

step "the Files tab opens B and G, the PR tab does not"
text 2
wait_for "Files ("
text G
wait_for "commits · last 50"
keys escape
wait_gone "commits · last 50"
text B
wait_for "$base_box"
text newer
keys enter
wait_for "vs newer" "Changes (3)"
text 3
wait_for "Add b #7"
text B
wait_for "press 1 for the changes"
lacks "$base_box" || fail "B opens on the PR tab"
text 1
wait_for "vs newer"
quit

step "-base wins over the saved base, and B does not change it"
start "$picks" -config "$config" -scope branch -base v1.0
resize 120 30
wait_for "vs v1.0" "Changes (5)"
text B
wait_for "the -base flag sets the base"
quit

step "the picked base comes back after a restart"
start "$picks" -config "$config" -scope branch
resize 120 30
wait_for "vs newer" "Changes (3)"

step "a base that is deleted keeps the diff and says why, and the next rexdiff takes the default branch"
git -C "$picks" branch -qD newer
text r
wait_for "refresh failed: no merge base with newer" "Changes (3)"
quit
start "$picks" -config "$config" -scope branch
resize 120 30
wait_for "vs origin/trunk" "Changes (5)"
quit

# Here the local main is behind origin/main, and pages has its own root.
stale=$work/stale
mkdir -p "$stale"
cd "$stale"
git init -q -b main
{
	commit main 1 root.txt "root commit"
	commit topic 2 theirs.txt "work of others" refs/heads/main
	printf 'reset refs/remotes/origin/main\nfrom refs/heads/topic\n\n'
	commit topic 3 mine.txt "a subject of seventy characters, which is a usual length for a subject"
	commit topic 4 more.txt "a short one"
	commit pages 5 index.html "a branch with its own root"
} | git fast-import --quiet
git symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
git symbolic-ref HEAD refs/heads/topic
git reset -q --hard
cd "$root"

step "Enter picks the branch under the cursor, not a local one with the typed name"
start "$stale" -config "$config" -scope branch
resize 120 30
wait_for "vs origin/main" "Changes (2)"
text B
wait_for "$base_box"
text topic
wait_cursor topic
keys enter
wait_for "vs topic" "Changes (0)"
text B
wait_line "▶ topic " current
text main
wait_cursor "origin/main"
keys enter
wait_for "vs origin/main" "Changes (2)"

step "a branch without a common commit is no base, so the old one stays"
text B
wait_for "$base_box"
text pages
wait_cursor pages
keys enter
wait_for "no merge base with pages" "vs origin/main" "Changes (2)"

step "v marks the start of the range also on a commit with a long subject"
text G
wait_for "commits · 2 over origin/main"
text j
wait_cursor "a subject of seventy"
text v
wait_line "a subject of seventy" "range start"
keys escape
wait_gone "range start"
keys escape
wait_gone "commits · 2 over"
quit

step "a long commit list stops at 1000, and pages and the wheel move in it"
many=$work/many
mkdir -p "$many"
git -C "$many" init -q -b main
awk 'BEGIN {
	for (i = 1; i <= 1100; i++) {
		b = i == 1 ? "main" : "topic"
		printf "commit refs/heads/%s\ncommitter t <t@t> %d +0000\ndata <<E\nchange number %d.\nE\n", b, 1700000000 + i * 60, i
		if (i == 2) print "from refs/heads/main"
		printf "M 644 inline n.txt\ndata <<E\n%d\nE\n\n", i
	}
}' | git -C "$many" fast-import --quiet
git -C "$many" symbolic-ref HEAD refs/heads/topic
git -C "$many" reset -q --hard
start "$many" -config "$config"
resize 120 30
wait_for "no changes"
text G
wait_for "commits · newest 1000 over main"
wait_cursor "number 1100."
keys pagedown pagedown
wait_cursor "number 1070."
wait_gone "number 1100."
keys ctrl+d
wait_cursor "number 1062."
keys ctrl+u pageup
wait_cursor "number 1085."
wheel 65 "commits · newest" 5
wait_cursor "number 1080."
keys k
wait_cursor "number 1081."
keys enter
wait_for "Changes (1)" "1080" "1081"
quit
