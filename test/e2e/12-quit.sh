#!/bin/sh
# Section 12: how rexdiff ends, and what comes back in the next one.
. "$(dirname "$0")/lib.sh"

# These rexdiffs get their own TMPDIR, so that a step can see what they leave.
mkdir -p "$work/tmp"

# draws TEXT reports whether the block shows TEXT, at any size.
draws() { screen=$(rex capture -s "$session" -b "$block"); shows "$@"; }

# open DIR FLAGS... starts rexdiff and waits for its changes.
open() {
	start_env "TMPDIR=$work/tmp" "$@" -config "$config"
	resize 150 30
	wait_for "Changes ("
}

# signal NAME sends the signal and waits until rexdiff stops.
signal() {
	kill "-$1" "$(process .child.pid)"
	poll "SIG$1 does not stop rexdiff" stopped
}

# typed_text TEXT opens an empty comment box and checks that the up key brings
# TEXT back.
typed_text() {
	text c
	wait_for "enter save"
	keys up
	wait_for "│ $1"
}

# terminal_restored checks the terminal after rexdiff stopped. The
# blinking cursor and mode 2027 do not count, because Bubble Tea sets them.
terminal_restored() {
	left=$(rex block call -s "$session" -b "$block" modes | jq -r '.screen,
		(.modes[] | select(.set != (.default // false)) | .name
		| select(. != "grapheme_cluster" and . != "cursor_blinking"))' | tr '\n' ' ')
	[ "$left" = "primary " ] || fail "rexdiff leaves the terminal with: $left"
}

# no_files checks that no rexdiff left a temporary file or saved comments.
no_files() {
	left=$(find "$work/tmp" "$repo/.git/rexdiff" -mindepth 1 2> /dev/null || true)
	[ -z "$left" ] || fail "rexdiff leaves files: $left"
}

step "q and ctrl+c quit at once without comments, and leave the terminal and no files"
for key in q ctrl+c; do
	open "$repo"
	[ -n "$(ls -A "$work/tmp")" ] || fail "rexdiff has no temporary files, so the step checks nothing"
	keys "$key"
	wait_exit 0
	terminal_restored
	no_files
done

step "q and Q ask first, and a click or a second q does not quit"
open "$repo"
goto 1 "# Title"
comment keep
text Q
wait_for "1 unsent comment will be lost" "esc cancel · Q quit · s send 1 · y copy"
text qq
set -- $(at "will be lost")
mouse 0 "$1" "$2" M
mouse 0 "$1" "$2" m
mouse 0 1 "$rows" M
mouse 0 1 "$rows" m
resize 140 30 # a new frame, after rexdiff read the keys and the clicks
wait_for "1 unsent comment will be lost"
keys escape
wait_gone "will be lost"
text j
wait_for "💬 keep"
resize 150 30

step "y in the quit prompt copies the comments, s sends them, and rexdiff stays"
rm -f "$work/clip"
text q
wait_for "will be lost"
text y
wait_for "copied 1 comment"
wait_gone "💬" "will be lost"
poll "the clipboard has no review" file_has "$work/clip" "README.md:1" keep
goto 1 "# Title"
comment "sent from the prompt"
text q
wait_for "will be lost"
text s
wait_for "sent 1 comment to agent"
wait_gone "💬" "will be lost"
poll "the agent did not get the review" file_has "$work/agent.in" "sent from the prompt"
text q
wait_exit 0

step "q right after s does not warn about comments that the agent got"
open "$repo"
goto 1 "# Title"
comment "sent then quit"
text sq # q comes before or after the end of the send
poll "the agent did not get the review" file_has "$work/agent.in" "sent then quit"
poll "the question stays after the send" eval 'stopped || { draws "sent 1 comment" && lacks "will be lost"; }'
if running; then quit; fi

step "ctrl+c does not drop the text in the comment box"
open "$repo"
goto 1 "# Title"
text c
wait_for "enter save"
text "half a "
keys ctrl+c
text thought
wait_for "│ half a thought"

step "the comments, the typed text and the text that Esc dropped come back after the pane closes, or after kill -9"
keys enter
wait_for "💬 half a thought"
goto 5 "- one"
text c
wait_for "enter save"
text "not done"
wait_for "│ not done"
close_pane
open "$repo"
wait_for "restored 1 unsent comment. ↑ in an empty comment box brings back the text you typed"
wait_for "💬 half a thought"
goto 5 "- one"
typed_text "not done"
keys escape
wait_for "not saved"
signal KILL
rm -rf "$work/tmp" && mkdir "$work/tmp" # what kill -9 leaves is not a fault
open "$repo"
wait_for "💬 half a thought"
goto 5 "- one"
typed_text "not done"
keys escape
wait_gone "enter save"

step "an open edit of a comment keeps the comment and the new text"
click "💬 half a thought"
wait_for "enter save"
text " and more"
wait_for "│ half a thought and more"
close_pane
open "$repo"
wait_for "💬 half a thought"
wait_gone "and more"
goto 5 "- one"
typed_text "half a thought and more"
keys escape
wait_gone "enter save"

step "Q drops the comments and the text for good"
text q
wait_for "will be lost"
text Q
wait_exit 0
terminal_restored
no_files
open "$repo"
wait_gone "💬" restored
goto 1 "# Title"
text c
wait_for "enter save"
keys up
text empty
wait_for "│ empty"
keys escape
wait_gone "enter save"

step "comments on a range, a file and a commit come back, stale if the code changed"
printf 'one\ntwo\n' > "$repo/away.txt"
wait_for "Changes (6)"
text f
wait_header a.go
text "]jv"
text j
wait_cursor "return x"
comment "on a range"
text 2
wait_for "Files ("
text /away
wait_for "▶ away.txt"
keys enter
wait_header away.txt
goto 2 two
comment "on a file"
text g
wait_for "commits · 1 over main"
keys enter
wait_for "Changes (1)" "A b.go"
text "]"
wait_cursor "package a"
comment "on a commit"
close_pane
printf 'one\nother\n' > "$repo/away.txt"
open "$repo"
wait_for "3 unsent comments"
text l
wait_for "Comments (3)" "a.go:4-5  on a range" "b.go:1  on a commit"
wait_line "away.txt:2  on a file" stale
keys escape
wait_gone "Comments ("
text f
wait_header a.go
wait_for "💬 on a range"
text qQ
wait_exit 0
rm "$repo/away.txt"

step "another worktree does not get the comments"
git -C "$repo" worktree add -q "$work/tree" main
echo changed > "$work/tree/long.txt"
open "$repo"
goto 1 "# Title"
comment "in the first tree"
close_pane
open "$work/tree"
wait_for "Changes (1)"
wait_gone "💬" "unsent" restored
text q
wait_exit 0
open "$repo"
wait_for "💬 in the first tree" "1 unsent comment"
text qQ
wait_exit 0
git -C "$repo" worktree remove --force "$work/tree"

step "two rexdiffs close with the session, and the next one gets all the comments"
# A second session, so that the agent stays. The subshell keeps $session.
(
	session=$session-closed
	trap 'rex kill "$session" > /dev/null 2>&1 || true' EXIT
	rex new "$session" --cwd "$work" -- /bin/cat > /dev/null
	session_id=$(rex session inspect "$session" --json | jq -r .session_id)
	open "$repo"
	goto 1 "# Title"
	comment "from the first"
	first=$(process .child.pid)
	open "$repo"
	wait_gone "from the first"
	goto 5 "- one"
	comment "from the second"
	second=$(process .child.pid)
	rex kill "$session" > /dev/null
	poll "the first rexdiff runs after the session" gone "$first"
	poll "the second rexdiff runs after the session" gone "$second"
)
open "$repo"
wait_for "💬 from the first" "💬 from the second" "2 unsent comments"
one=$block
open "$repo" # only one rexdiff gets them
wait_gone "💬" unsent
text q
wait_exit 0
block=$one

step "the typed texts of two rexdiffs come back, one after the other"
goto 1 "# Title"
text "cfirst half"
wait_for "│ first half"
open "$repo"
goto 1 "# Title"
text "csecond half"
wait_for "│ second half"
close_pane
block=$one
close_pane
open "$repo"
goto 1 "# Title"
typed_text ""
until_screen eval 'shows "│ first half" || shows "│ second half"'
if shows "│ first half"; then other=second; else other=first; fi
keys ctrl+u up
wait_for "│ $other half"
keys escape
wait_gone "enter save"

step "a signal in each mode keeps the comments and the terminal, leaves no files, and gives exit code 1"
for mode in \
	'TERM true' \
	'HUP text c; wait_for "enter save"' \
	'TERM text q; wait_for "will be lost"' \
	'HUP text /long; wait_for "files 1"'; do
	goto 1 "# Title"
	eval "${mode#* }"
	signal "${mode%% *}"
	wait_exit 1
	terminal_restored
	[ -z "$(ls -A "$work/tmp")" ] || fail "rexdiff leaves $(ls -A "$work/tmp") after: $mode"
	open "$repo"
	wait_for "💬 from the first" "💬 from the second" "2 unsent comments"
done
text qQ
wait_exit 0
no_files

step "closing rexdiff does not make a deleted repository again"
git clone -q "$repo" "$work/deleted"
echo new > "$work/deleted/a.go"
open "$work/deleted"
goto 1 new
comment lost
delete "$work/deleted"
close_pane
[ ! -e "$work/deleted" ] || fail "the repository has $(cd "$work/deleted" && find . -type f)"

step "a shell shows its old screen and echoes keys after rexdiff"
cat > "$work/in-shell" << END
#!/bin/sh
echo "before the review"
"$bin" "\$@"
echo "after the review: \$?"
exec cat
END
chmod +x "$work/in-shell"
block=$(rex run -s "$session" --cwd "$repo" --shell=none --keep-open --focus=false --json -- \
	/usr/bin/env PATH="$tools_path" HOME="$work/home" "$work/in-shell" -config "$config" "$repo" | jq -r '.block_ids[0]')
poll "rexdiff shows no changes" draws "Changes (5)"
lacks "before the review" || fail "the old screen shows under rexdiff"
text q
poll "the shell does not come back" draws "before the review" "after the review: 0"
lacks "Changes (5)" || fail "rexdiff stays on the screen of the shell"
text "typed later"
poll "the shell does not echo" draws "typed later"
