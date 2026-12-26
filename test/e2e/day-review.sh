#!/bin/sh
# A usual round: comment, send, watch the agent work, look at its fix, and send
# again.
. "$(dirname "$0")/lib-day.sh"
change a.go 20 "// a new twenty"

step "the first review reaches the agent"
open "$repo"
wait_for "Changes (1)" "a.go  +1 -1"
text "]j"
wait_cursor "// a new twenty"
comment "rename this"
text s
wait_for "sent 1 comment to agent"
wait_gone "💬"
got agent "a.go:20" "+// a new twenty" "rename this"

step "the turn of the agent shows what it did, and only that"
text t
wait_for "waiting for the first turn"
start_turn agent "$repo"
change a.go 20 "// a better twenty"
wait_for "working" "Changes (1)" "// a better twenty"
tell agent idle
wait_for "s ago" "// a new twenty" "// a better twenty"

step "the second review starts on its own line, although the user did not press Enter in the agent"
goto 20 "// a better twenty"
comment "still wrong"
text s
wait_for "sent 1 comment to agent"
got agent "still wrong"
own_lines() { [ "$(grep -c '^a.go:20$\|~a.go:20$' "$work/agent.in")" -eq 2 ]; }
own_lines || fail "the agent has: $(cat "$work/agent.in")"

step "u shows the whole change again, with the cursor on the same line"
text u
wait_for "Changes (1)" "// a 20" "// a better twenty"
wait_gone "// a new twenty"
wait_cursor "// a better twenty"
quit
