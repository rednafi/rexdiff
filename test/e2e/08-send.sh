#!/bin/sh
# Section 8: what s and y do with the review, and what the agent gets.
. "$(dirname "$0")/lib.sh"

# The agent of lib.sh goes, because the first step needs none.
rex run -s "$session" --cwd "$work" --shell=none --focus=false -- /bin/cat > /dev/null
dismiss "$agent"

# set_state NAME BLOCK STATE
set_state() {
	tell "$1" "$3"
	poll "the agent $1 is not $3" is_in_state "$2" "$3"
}

# got NAME TEXT reports whether the agent got one paste of TEXT, which ends its
# line, and no other byte, such as an Enter.
got() { printf '\033[200~%s\n\033[201~' "$2" | cmp -s - "$work/$1.in"; }

got_nothing() { [ ! -s "$work/$1.in" ] || fail "the agent $1 got: $(cat "$work/$1.in")"; }

# add_long BYTES comments with a text of about BYTES bytes.
add_long() {
	printf 'c\033[200~' | rex send -s "$session" -b "$block"
	i=0
	while [ $((i * 30000)) -lt "$1" ]; do
		awk 'BEGIN { for (i = 0; i < 600; i++) print "a line of a long review, with 50 bytes in each one" }' |
			rex send -s "$session" -b "$block"
		i=$((i + 1))
	done
	printf '\033[201~' | rex send -s "$session" -b "$block"
	keys enter
	wait_for "comment added"
}

# rexdiff finds rex in REX_BIN_DIR. The rex there waits before it lists the
# agents or pastes while the file hold-list or hold-paste exists. Paste N and
# the ones after it fail if the file fail-paste holds N.
mkdir -p "$work/slow"
cat > "$work/slow/rex" << EOF2
#!/bin/sh
case "\$*" in
*session.list_blocks*)
	while [ -e "$work/hold-list" ]; do sleep 0.05; done ;;
*block.event*)
	echo paste >> "$work/pastes"
	while [ -e "$work/hold-paste" ]; do sleep 0.05; done
	if [ -e "$work/fail-paste" ] && [ "\$(wc -l < "$work/pastes")" -ge "\$(cat "$work/fail-paste")" ]; then
		echo "Error: no paste today" >&2
		exit 1
	fi ;;
esac
exec "$REXDIFF_REX" "\$@"
EOF2
cat > "$work/slow/rexdiff" << EOF2
#!/bin/sh
REX_BIN_DIR="$work/slow" exec "$bin" "\$@"
EOF2
chmod +x "$work/slow"/*
bin=$work/slow/rexdiff

mono=$work/mono # an agent can work above the repository
svc=$mono/svc
git init -q -b main "$svc"
mkdir "$svc/sub"
printf 'same\nold\nend\n' > "$svc/a.txt"
echo gone > "$svc/$(printf 'tab\there.txt')"
numbered line 1 9 > "$svc/sub/f.txt"
git -C "$svc" add . && git -C "$svc" commit -qm first
printf 'same\n\tnew "q" \\ <&>\nend\n' > "$svc/a.txt"
rm "$svc/$(printf 'tab\there.txt')"

step "s says that there is no comment, or no agent, also after an agent stopped in its shell"
cat > "$work/shell" << EOF2
#!/bin/sh
stty -icanon -echo min 1 time 0
/bin/sh -c 'printf "\033]7501;state=idle:app=pi\007"; read -r line'
echo "the shell is back"
exec cat >> "$work/shell.in"
EOF2
chmod +x "$work/shell"
shell=$(rex run -s "$session" --cwd "$svc" --label shell --shell=none --focus=false --json -- "$work/shell" | jq -r '.block_ids[0]')
poll "the agent reports no status" is_in_state "$shell" idle
rex send-key -s "$session" -b "$shell" enter
shell_back() { rex capture -s "$session" -b "$shell" | grep -q "the shell is back"; }
poll "the agent does not stop" shell_back
start "$svc" -config "$config"
resize 150 30
wait_for "Changes (2)" "no agent"
text s
wait_for "no comments yet"
goto 1 same
comment lonely
text s
wait_for "no agent in this session, press y to copy" "💬 lonely"
[ ! -s "$work/shell.in" ] || fail "the shell got the review"
discard
dismiss "$shell"

step "the agent gets the prefix, each path and range, and each line with its sign"
hire cc "$svc"
cc=$hired
start "$svc" -config '{"review_prefix": "Please fix:\n\n", "focus_agent_after_send": false}'
resize 150 30
wait_for "Changes (2)" "send → 1 agent"
goto 1 same
text vjjj
wait_cursor end
comment "the range"
text f
wait_header '"tab\there.txt"'
text "]"
wait_cursor gone
text ctwo
keys shift+enter
text "  lines"
keys enter
wait_for "💬 two"
text s
wait_for "sent 2 comments to cc"
wait_gone "💬"
poll "the agent did not get exactly the review" got cc 'Please fix:

a.txt:1-3
 same
-old
+	new "q" \ <&>
 end
the range

"tab\there.txt":1 (removed)
-gone
two
  lines'
has_focus() { [ "$(focused)" = "$1" ]; }
! has_focus "$cc" || fail "the focus goes to the agent, although focus_agent_after_send is false"

step "s marks a comment as stale if its line changed"
: > "$work/cc.in"
text 2
wait_for "Files ("
text /sub/f
wait_for "▶ sub/f.txt"
keys enter
wait_header sub/f.txt
goto 3 "line 3"
comment "on a file"
numbered line 1 9 | sed 's/line 3/line three/' > "$svc/sub/f.txt"
wait_for "stale on a file"
text s
wait_for "sent 1 comment to cc"
poll "the agent did not get the stale review" got cc 'Please fix:

sub/f.txt:3 (stale)
 line 3
on a file'
git -C "$svc" checkout -q sub/f.txt
quit

step "the focus goes to the agent after a send"
: > "$work/cc.in"
start "$svc"
resize 150 30
wait_for "Changes (2)" "send → 1 agent"
goto 1 same
comment focus
! has_focus "$cc" || fail "the agent has the focus before the send"
text s
wait_for "sent 1 comment to cc"
poll "the agent does not have the focus" has_focus "$cc"

step "s waits for an agent that asks, and for a paste that fails"
: > "$work/cc.in"
comment keep
set_state cc "$cc" blocked
text s
wait_for "answer cc's prompt first, press y to copy" "💬 keep"
set_state cc "$cc" working
echo 1 > "$work/fail-paste"
text s
wait_for "paste into cc: no paste today, press y to copy" "💬 keep"
rm "$work/fail-paste"
got_nothing cc
text s
wait_for "sent 1 comment to cc"
poll "a working agent did not get the review" got cc 'a.txt:1
 same
keep'

step "s keeps the comments that are added or changed during a send"
: > "$work/cc.in"
comment first
: > "$work/hold-paste"
: > "$work/pastes"
text s
poll "no paste starts" test -s "$work/pastes"
text s
wait_for "a send runs"
# rexdiff gives up a send after 10 seconds, so type it all at once.
printf 'e changed\r:3\rcsecond\r' | rex send -s "$session" -b "$block"
wait_for "💬 first changed" "💬 second"
rm "$work/hold-paste"
wait_for "sent 1 comment to cc" "💬 first changed" "💬 second"
poll "the agent did not get the review of the first s" got cc 'a.txt:1
 same
first'

step "s and y work in the list of the comments"
: > "$work/cc.in"
text ls
wait_for "sent 2 comments to cc"
wait_gone "Comments ("
poll "the agent did not get the review from the list" got cc 'a.txt:1
 same
first changed

a.txt:3
 end
second'
comment listed
text ly
wait_for "copied 1 comment"
wait_gone "Comments ("
poll "the clipboard has no exact review" file_is "$work/clip" 'a.txt:3
 end
listed'

step "s sends a review of more than 64 KB in parts, and says how many arrived"
add_long 60000
: > "$work/pastes"
echo 2 > "$work/fail-paste"
text s
wait_for "only 1 of 2 parts reached cc, clear its input: no paste today, press y to copy" "💬"
rm "$work/fail-paste"
: > "$work/cc.in"
text s
wait_for "sent 1 comment to cc"
# The part of the failed paste can still arrive, so count from the last paste.
long_arrived() {
	[ "$(awk '/\033\[200~/ { n = 0 } /a line of a long review/ { n++ } END { print n + 0 }' "$work/cc.in")" -eq 1200 ]
}
poll "the agent did not get all of the long review" long_arrived

step "y copies a review that is too large to send"
add_long 270000
text s
wait_for "review too large to send, press y to copy"
rm "$work/clip"
text y
wait_for "copied 1 comment"
clip_is_long() { [ -f "$work/clip" ] && [ "$(grep -c 'a line of a long review' "$work/clip")" -eq 5400 ]; }
poll "the clipboard does not have all of the review" clip_is_long
quit

step "the list of agents takes arrows, a number or a name, Enter and Esc"
: > "$work/cc.in"
hire dd "$svc"
dd=$hired
start "$svc" -agent "$dd" -config "$config"
resize 150 30
wait_for "Changes (2)" "send → 2 agents"
goto 1 same
comment picked
text s
wait_for "send to which agent?" "1  cc" "2  dd"
wait_line "▶ 2  dd" "opened beside"
keys up
wait_cursor "1  cc"
keys down
wait_cursor "2  dd"
text 1
wait_cursor "1  cc"
keys ctrl+u
text dd
wait_cursor "2  dd"
keys escape
wait_gone "send to which agent?" "sending…"
wait_for "💬 picked"
set_state cc "$cc" blocked
text s
wait_line "1  cc" "at a prompt"
set_state cc "$cc" idle
text 1
wait_cursor "1  cc"
got_nothing cc
keys enter
wait_for "sent 1 comment to cc"
poll "the picked agent did not get the review" got cc 'a.txt:1
 same
picked'

step "the list of agents takes clicks and the wheel"
: > "$work/cc.in"
comment clicked
text s
wait_line "▶ 1  cc" "last used"
wheel 65 "1  cc" 1
wait_cursor "2  dd"
click "Changes (2)" # outside the list
wait_gone "send to which agent?"
wait_for "💬 clicked"
click "send → 2 agents"
wait_cursor "1  cc"
click "2  dd"
wait_cursor "2  dd"
got_nothing dd
click "2  dd"
wait_for "sent 1 comment to dd"
poll "the clicked agent did not get the review" got dd 'a.txt:1
 same
clicked'
got_nothing cc

step "the list of agents does not hide an open comment box, and says if the picked agent closed"
comment early
: > "$work/hold-list"
text s
wait_for "sending…"
text "chalf a tho"
wait_for "half a tho"
rm "$work/hold-list"
wait_for "several agents: close the box, then press s to pick one" "half a tho"
text ught
keys enter
wait_for "💬 half a thought" "💬 early"
text s
wait_for "2  dd"
dismiss "$dd"
text 2
wait_cursor "2  dd"
keys enter
wait_for "dd closed, press y to copy" "💬 early"
discard

step "an agent above or below the repository gets the path from its directory"
hire up "$mono"
up=$hired
dismiss "$cc"
start "$svc" -agent "$up" -config "$config"
resize 150 30
wait_for "Changes (2)" "send → 1 agent"
goto 1 same
comment above
text s
wait_for "sent 1 comment to up"
poll "the review does not name svc/a.txt" got up 'svc/a.txt:1
 same
above'
comment above
text y
wait_for "copied 1 comment"
poll "the copy does not name svc/a.txt" file_has "$work/clip" "svc/a.txt:1"
hire low "$svc/sub"
wait_for "send → 2 agents"
rex block rename "$up" "" -s "$session" # Rex then shows its long command
resize 80 30
comment below
text s # it asks, although only one of the two works in the repository
wait_line "▶ " "… " "last used" # a long name does not hide the mark
click "  low"
wait_cursor "  low"
click "  low"
wait_for "sent 1 comment to low"
poll "the review does not name ../a.txt" got low '../a.txt:1
 same
below'
quit
dismiss "$hired"

step "y keeps the comments if the copy fails"
mkdir "$work/no-clip"
printf '#!/bin/sh\nexec "%s" "$@"\n' "$(command -v git)" > "$work/no-clip/git"
printf '#!/bin/sh\nexit 3\n' > "$work/no-clip/xclip"
chmod +x "$work/no-clip"/*
start_env "PATH=$work/no-clip" "$svc" -config "$config"
resize 150 30
wait_for "Changes (2)" "send →"
goto 1 same
comment uncopied
text y
wait_line "copy failed  ? all keys"
rm "$work/no-clip/xclip"
text y
wait_for "copy failed: install wl-clipboard, xclip, or xsel" "💬 uncopied"
discard

step "outside Rex, s points to y"
start_env "REX_BLOCK= REX_SESSION=" "$svc" -config "$config"
resize 150 30
wait_for "Changes (2)" "not in Rex"
goto 1 same
comment outside
text s
wait_for "not in Rex, press y to copy" "💬 outside"
discard
