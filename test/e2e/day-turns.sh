#!/bin/sh
# Turns of the agent, long and short, with a sleep of the laptop in between.
. "$(dirname "$0")/lib-day.sh"

step "an edit of the user between two turns is not in the second turn"
open "$repo" -scope last-turn
wait_for "waiting for the first turn"
start_turn agent "$repo"
echo 1 > "$repo/one.txt"
wait_for "working" "A one.txt"
tell agent idle
wait_for "s ago"
noticed eval 'echo mine > "$repo/mine.txt"'
start_turn agent "$repo"
echo 2 > "$repo/two.txt"
wait_for "working" "A two.txt" "Changes (1)"

step "a comment in one turn is still there in the next one"
goto 1 2
comment "about two"
tell agent idle
wait_for "s ago"
start_turn agent "$repo"
echo 3 > "$repo/three.txt"
wait_for "A three.txt" "Changes (1)" "● 1 unsent comment"
tell agent idle
text u
wait_for "Changes (4)"
text l
keys enter
wait_header two.txt
wait_for "💬 about two"

step "a turn of a moment does not show its files under the turn before it"
text t
wait_for "A three.txt" "s ago"
tell agent working
echo 4 > "$repo/four.txt"
tell agent idle
short_turn() { lacks three.txt && { shows "A four.txt" || shows "could snapshot"; }; }
until_screen short_turn

step "after the laptop slept, the turn has ended, and u has all the files"
start_turn agent "$repo"
echo 5 > "$repo/five.txt"
wait_for "working" "A five.txt"
pid=$(process .child.pid)
kill -STOP "$pid"
echo 6 > "$repo/six.txt"
tell agent idle
poll "the agent does not rest" is_in_state "$agent" idle
kill -CONT "$pid"
wait_for "s ago" "A five.txt" "A six.txt" "Changes (2)"
text u
wait_for "Changes (7)"
text s
wait_for "sent 1 comment to agent"
got agent "two.txt:1" "about two"
quit
