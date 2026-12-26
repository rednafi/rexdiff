#!/bin/sh
# What an open rexdiff shows after a change from outside.
. "$(dirname "$0")/lib.sh"

# in_ops CMD... runs a command in the repository ops. A command such as a
# merge with a conflict fails on purpose, so the screen is the check.
ops=$work/ops
in_ops() { (cd "$ops" && "$@") > /dev/null 2>&1 || true; }

# reloads_seen prints how many changes of files rexdiff has noticed.
reloads_seen() { grep -c 'msg=watch.*files=true' "$work/log" || true; }

mkdir -p "$ops/d"
cd "$ops"
git init -q -b main
printf 'package a\n\nfunc A() int {\n\treturn 1\n}\n' > a.go
numbered line 1 40 > long.txt
printf '# Title\n\n- one\n' > notes.md
echo deep > d/deep.txt && echo low > d/low.txt
echo move > move.txt
echo swap > swap.txt
echo 'out/' > .gitignore
git add . && git commit -qm first
git update-ref refs/remotes/origin/main main
git symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
git remote add origin https://github.com/o/r.git
git checkout -qb other
printf 'package a\n\nfunc A() int {\n\treturn 8\n}\n' > a.go
git commit -qam "other a"
git checkout -qb pick main
echo pick > pick.txt
git add . && git commit -qm "add pick"
git checkout -qb clash main
printf 'package a\n\nfunc A() int {\n\treturn 9\n}\n' > a.go
git commit -qam "clash a"
git checkout -qb feat main
numbered line 1 40 | sed 's/^line 40$/last/' > long.txt
cd "$root"

step "a change of another file keeps the cursor and the open fold, also with a locked index"
start "$ops" -config "$config"
resize 150 30
wait_for "Changes (1)" "long.txt  +1 -1"
goto 20 "line 20"
in_ops git add .
touch "$ops/.git/index.lock"
echo "var B = 2" >> "$ops/a.go"
echo new > "$ops/new.txt"
wait_for "Changes (3)" "M a.go" "M long.txt" "A new.txt"
header long.txt || fail "the reload shows another file"
on_line "▶" "line 20" || fail "the reload moves the cursor"
rm "$ops/.git/index.lock"

step "a comment box stays open during git stash, and git stash pop shows the comment"
text c
text "typed "
wait_for "typed" "enter save"
seen=$(reloads_seen)
in_ops git stash -u
poll "rexdiff does not notice the stash" eval '[ "$(reloads_seen)" -gt "$seen" ]'
text "before and after"
wait_for "typed before and after" "enter save" "Changes (3)"
keys enter
wait_for "no changes" "Changes (0)"
in_ops git stash pop
wait_for "Changes (3)" "●1"
open_file long.txt
keys tab
wait_line "💬 typed before and after"
lacks stale || fail "the comment is stale"
text nd
wait_gone "💬"

step "git commit empties the uncommitted changes, and the branch scope follows an amend, a fetch and a cherry-pick"
in_ops sh -c 'git add . && git commit -m "all of it"'
wait_for "no changes" "Changes (0)"
text b
wait_for "vs origin/main" "Changes (3)"
in_ops sh -c 'echo more > more.txt; git add .; git commit --amend -m "amended title"'
wait_for "Changes (4)" "A more.txt"
in_ops git fetch . +feat:refs/remotes/origin/main
wait_for "Changes (0)" "no changes"
in_ops sh -c 'git update-ref refs/remotes/origin/main main; git checkout -b picked main; git cherry-pick pick'
wait_for "Changes (1)" "A pick.txt"

step "a picked commit stays after an amend, and G lists the new commit"
text g
wait_for "commits · 1 over origin/main" "add pick"
keys enter
wait_for "Changes (1)"
in_ops git commit --amend -m "last title"
text G
wait_for "commits · 1 over origin/main" "last title"
lacks "add pick" || fail "the picker lists a commit that is gone"
keys escape
wait_gone "last title"
wait_for "Changes (1)" "A pick.txt"

step "a rebase in conflict shows the markers, and its abort takes them away"
text b
wait_for "vs origin/main" "Changes (1)" "A pick.txt"
in_ops sh -c 'git checkout clash && git rebase other'
wait_for "vs origin/main" "<<<<<<<" "return 8" "return 9" ">>>>>>>"
in_ops git rebase --abort
wait_gone "<<<<<<<" "return 8"
wait_for "Changes (1)" "return 9"

step "a rename, a deleted directory, a file that becomes a directory and an edit of .gitignore show"
text u
wait_for "no changes"
in_ops sh -c 'mv move.txt moved.txt; rm -r d swap.txt; mkdir swap.txt; echo in > swap.txt/in; echo obj > built.o'
wait_for "Changes (6)" "R move.txt → moved.txt" "D deep.txt" "D low.txt" "D swap.txt" "A swap.txt/in" "A built.o"
in_ops sh -c 'echo "*.o" >> .gitignore'
wait_for "Changes (6)" "M .gitignore"
lacks "built.o" || fail "the ignored file shows"

step "git reset and git clean drop the changes, and the find bar counts the hits in new text"
in_ops sh -c 'git reset --hard && git clean -fdx && echo "// hit" >> a.go'
wait_for "Changes (1)" "// hit"
keys ctrl+f
text hit
keys enter
wait_for "find hit" "1/1"
in_ops sh -c 'echo "// hit" >> a.go'
wait_for "find hit" "1/2" "+2 -0"
keys escape
wait_gone "find hit"

step "a reload keeps both sides, and Markdown stays rendered"
resize 220 30
text "|"
in_ops sh -c 'sed "s/return 9/return 10/" a.go > a.new; mv a.new a.go; printf -- "- **two**\n" >> notes.md'
wait_line "return 9" "return 10"
text "|"
resize 150 30
text f
wait_header notes.md
text m
wait_for "• two"
in_ops sh -c 'printf -- "- **three**\n" >> notes.md'
wait_for "• two" "• three"
text m
wait_for "**three**"

step "when the file on the screen has no more changes, the next one shows"
in_ops sh -c 'echo more >> long.txt'
wait_for "Changes (3)"
text F
wait_header long.txt
in_ops git checkout long.txt
wait_for "Changes (2)"
wait_header notes.md

step "the Files tab follows an edit, a new file, a deleted file and a new ignored directory"
in_ops git checkout a.go
wait_for "Changes (1)"
text /a.go
wait_for "▶ a.go"
keys enter
wait_header a.go
wait_for "Files (8)"
in_ops sh -c 'echo "// from outside" >> a.go; echo new > zz.txt'
wait_for "Files (9)" "// from outside" "zz.txt"
header a.go || fail "the reload shows another file"
in_ops sh -c 'echo more >> d/deep.txt'
wait_line "▸ d/" "•" # a closed folder with a change
in_ops git checkout d/deep.txt
in_ops sh -c 'mkdir out; echo 1 > out/one.bin'
wait_for "▸ out/"
in_ops rm a.go
wait_for "Files (8)"
wait_gone "a.go" "// from outside"

step "an open search finds a new file"
text /later
wait_for "files 0" "no matches"
echo late > "$ops/later.txt"
wait_for "files 1" "▶ later.txt" "preview · later.txt"
keys escape
wait_gone "preview"

step "hundreds of new files show behind the open help"
text 1
wait_for "Changes (4)"
text "?"
wait_for "pick commits"
# The rename adds all of them at once.
mkdir "$work/many"
(cd "$work/many" && i=0 && while [ $i -lt 300 ]; do echo $i > $i.txt; i=$((i + 1)); done)
mv "$work/many" "$ops/many"
wait_for "Changes (304)" "pick commits"
keys escape
wait_gone "pick commits"
quit

step "in a linked worktree, commits there and on the base in the main worktree show"
in_ops sh -c 'git reset --hard && git clean -fdxq && git checkout -b release/1 main && git worktree add -b wt ../ops-wt pick'
echo wt > "$work/ops-wt/wt.txt"
start "$work/ops-wt" -config "$config" -scope branch -base release/1
resize 150 30
wait_for "vs release/1" "Changes (2)" "A pick.txt" "A wt.txt"
in_ops git merge --ff-only pick
wait_for "Changes (1)" "A wt.txt"
text u
wait_for "Changes (1)" "A wt.txt"
(cd "$work/ops-wt" && git add . && git commit -qm wt)
wait_for "Changes (0)" "no changes"
quit
