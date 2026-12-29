#!/bin/sh
# The command line, the errors at the start, and repositories in an odd state.
. "$(dirname "$0")/lib.sh"

# start_as DIR COMMAND starts rexdiff with a shell command, such as
# 'rexdiff -wrap off sub', in DIR. start always gives the repository as the
# last argument, and an absolute one.
start_as() {
	printf '#!/bin/sh\nPATH=%s:$PATH\nexec %s\n' "$(dirname "$bin")" "$2" > "$work/command"
	chmod +x "$work/command"
	real_bin=$bin bin=$work/command
	start "$1"
	bin=$real_bin
}

# cli STATUS TEXT ARGS... runs rexdiff outside Rex and without a terminal. It
# checks the exit status and one text of the output.
cli() {
	want_status=$1 want_text=$2
	shift 2
	status=0
	screen=$(cd "$start_repo" && env REX_SESSION= REX_BLOCK= REXDIFF_AGENT= REXDIFF_LOG= REXDIFF_RESUME= \
		EDITOR= VISUAL= HOME="$work/home" XDG_CONFIG_HOME= PATH="$tools_path" \
		perl -MPOSIX -e 'POSIX::setsid(); exec @ARGV' "$bin" "$@" 2>&1 < /dev/null) || status=$?
	[ "$status" = "$want_status" ] || fail "rexdiff $* exits with $status, want $want_status"
	shows "$want_text" || fail "rexdiff $* does not say: $want_text"
}

# These steps change files and commits, so they use a copy of the repository.
start_repo=$work/start/repo
mkdir -p "$work/start" "$work/start/plain"
cp -R "$repo" "$start_repo"
rm -rf "$start_repo/.git/rexdiff"
mkdir "$start_repo/sub"
echo "package sub" > "$start_repo/sub/sub.go"

step "-h names each flag, and -version prints only the version"
cli 0 "usage: rexdiff [flags] [repo]" -h
for name in agent base check config layout log scope version wrap; do
	shows "  -$name" || fail "-h does not name -$name"
done
cli 0 "(devel)" -version
[ "$screen" = "(devel)" ] || fail "-version prints more than the version"

step "a wrong command line, or no terminal, stops rexdiff and says why"
cli 2 "flag provided but not defined: -nope" -nope
cli 2 "flag needs an argument: -scope" -scope
cli 2 'unknown argument "-wrap=off" (flags go before the repo)' . -wrap=off
cli 1 'invalid value for -scope: expected one of uncommitted, branch, last-turn, not "Branch"' -scope Branch
cli 1 'invalid value for -layout: expected one of unified, split, not "wide"' -layout wide
cli 1 'invalid value for -wrap: expected one of on, off, not "ON"' -wrap ON
cli 1 'config: unknown key "layuot"' -config '{"layuot": "split"}'
cli 1 "config: jsontext: unexpected EOF" -config '{'
cli 1 "open log $work: is a directory" -log "$work"
cli 1 "TTY"

step "an error at the start stays on the screen until a key closes it"
echo "gitdir: $work/nowhere" > "$work/start/plain/.git"
start_as "$start_repo" "rexdiff ../plain"
resize 50 14
wait_for "gitfile does not point to a valid" "esc close"
text x
keys enter
resize 24 24
wait_for "to a valid repository:" "esc close"
keys escape
wait_exit 1
rm "$work/start/plain/.git"
start "$work/start/plain"
resize 58 14
wait_for "no git repository to review in" "esc close"
text q
wait_exit 1
start_as "$start_repo" "env GIT_TEST_ASSUME_DIFFERENT_OWNER=1 rexdiff"
resize 50 24
wait_for "dubious ownership" safe.directory "esc close" # with the command that helps
keys escape
wait_exit 1
start_as "$start_repo" "env REXDIFF_LOG=$work/nowhere/log rexdiff"
resize 50 14
wait_for "open log" "esc close"
keys escape
wait_exit 1
start_as "$start_repo" "env PATH=$(dirname "$bin") rexdiff"
resize 58 14
wait_for "git is not installed" "esc close"
keys ctrl+c
wait_exit 1

step "-scope, -base, -layout and -wrap set the first view"
start "$start_repo" -scope branch -base HEAD~1 -layout split -wrap off
resize 220 30
wait_for "vs HEAD~1" "Changes (7)" "b.go"
text f
wait_header README.md
wait_line "Some text." "Some **new** text"
text fffff
wait_header wide.txt
wait_gone needle
text w
wait_for "needle end" "needle changed"
quit

step "-scope and -layout win over the settings"
start "$start_repo" -config '{"layout": "split", "default_scope": "branch"}' \
	-layout unified -scope last-turn -base nosuch
resize 220 30
wait_for "no agent works here"
text u
wait_for "Changes (6)"
text f
wait_header README.md
wait_for "Some text." "Some **new** text"
until_screen eval '! on_line "Some text." "Some **new** text"'

step "a -base that does not exist shows an error, and the other scopes work"
text b
wait_for "vs nosuch" "no merge base with nosuch" "Changes (0)"
text u
wait_for "Changes (6)" "sub.go"
quit

step "-agent and REXDIFF_AGENT name the agent beside rexdiff, by label or ID"
hire left "$start_repo"
left=$hired
hire right "$start_repo"
right=$hired
# picks LABEL checks that the list of agents starts at the agent LABEL.
picks() {
	resize 150 30
	wait_for "Changes (6)" "send → 3 agents"
	text "]"
	wait_cursor "package sub"
	text c
	text note
	keys enter
	wait_for "💬 note"
	text s
	wait_cursor "$1" "opened beside"
	keys escape
	wait_gone "send to which agent?"
	text q
	wait_for "1 unsent comment will be lost"
	text Q
	wait_exit 0
}
start "$start_repo" -agent right
picks right
start_as "$work/start" "env REXDIFF_AGENT=$left REXDIFF_LOG=$work/env_log rexdiff repo"
picks left
file_has "$work/env_log" "key=" || fail "REXDIFF_LOG writes no log"
dismiss "$left"
dismiss "$right"

step "rexdiff opens the repository of the directory, also below a link"
ln -s repo/sub "$work/start/link"
start_as "$work/start/link" "env REXDIFF_LOG=$log rexdiff"
resize 150 30
wait_for "Changes (6)" "sub/sub.go" "README.md"
noticed write_file "$start_repo/above.go" "package a" # above the start directory
wait_for "Changes (7)" "above.go"
rm "$start_repo/above.go"
wait_for "Changes (6)"
quit

step "a linked worktree shows its own changes and its own branch"
worktree=$work/start/worktree
git -C "$start_repo" worktree add -q "$worktree" -b topic main
echo tree > "$worktree/tree.txt"
start "$worktree"
resize 150 30
wait_for "Changes (1)" "A tree.txt"
git -C "$worktree" add .
git -C "$worktree" commit -qm "add tree"
wait_for "Changes (0)" "no changes"
text b
wait_for "vs main" "Changes (1)" "A tree.txt"
text G
wait_for "commits · 1 over main" "add tree"
keys escape
wait_gone "commits · 1 over main"

step "a detached HEAD compares with the default branch"
git -C "$worktree" checkout -q --detach feat
wait_for "vs main" "Changes (1)" "A b.go"
text G
wait_for "commits · 1 over main" "add b"
keys escape
wait_gone "commits · 1 over main"
git -C "$worktree" checkout -q --detach main
wait_for "vs main" "Changes (0)" "no changes"
quit

step "an empty repository says so, shows its first file, and finds its first branch"
new_repo=$work/start/new
git init -q -b main "$new_repo"
start "$new_repo"
resize 150 30
wait_for "Changes (0)" "no changes"
text 2
wait_for "Files (0)" "no files"
text 1
echo hello > "$new_repo/first.txt"
wait_for "Changes (1)" "A first.txt" "hello"
git -C "$new_repo" add .
git -C "$new_repo" commit -qm first
git -C "$new_repo" checkout -qb feat
echo two > "$new_repo/second.txt"
git -C "$new_repo" add .
git -C "$new_repo" commit -qm second
wait_for "Changes (0)"
text b
wait_for "vs main" "Changes (1)" "A second.txt"
quit

step "a broken index shows the error of git, until the index works again"
cp "$start_repo/.git/index" "$work/start/index"
echo junk > "$start_repo/.git/index"
start "$start_repo"
resize 150 30
wait_for "index file" "smaller than expected" "Changes (0)"
text 2
wait_for "Files (0)" "file list failed: git ls-files"
wait_gone "no files" # git did not say so
text 1
cp "$work/start/index" "$start_repo/.git/index"
wait_for "Changes (6)" "sub/sub.go" "README.md"
quit

step "a file whose old version git lost says so, and does not show as new"
lost=$work/start/lost
cp -R "$repo" "$lost"
object=$(git -C "$lost" rev-parse HEAD:a.go)
rm -f "$lost/.git/objects/$(printf %.2s "$object")/${object#??}"
start "$lost"
resize 150 30
wait_for "Changes (5)" "README.md  +1 -1"
text f
wait_header a.go
wait_for "git lost a version of the file"
quit
