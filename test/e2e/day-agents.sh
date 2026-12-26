#!/bin/sh
# The agent asks, stops and moves away, and others come. The review never goes
# to the wrong place.
. "$(dirname "$0")/lib-day.sh"
change a.go 20 "// a new twenty"
set_state() {
	tell "$1" "$3"
	poll "the agent $1 is not $3" is_in_state "$2" "$3"
}

step "an agent that asks a question gets no review, and gets it after the answer"
open "$repo"
wait_for "send → 1 agent"
text "]j"
wait_cursor "// a new twenty"
comment "wait for me"
set_state agent "$agent" blocked
text s
wait_for "answer agent's prompt first" "💬 wait for me"
[ ! -s "$work/agent.in" ] || fail "the agent got the review as its answer"
set_state agent "$agent" working
text s
wait_for "sent 1 comment to agent"
got agent "a.go:20" "wait for me"

step "after the agent stops, s says that nobody is here, and keeps the comment"
hire late "$work" # an agent in another directory, so that the session goes on
dismiss "$agent"
dismiss "$hired"
wait_for "no agent"
comment "is anybody here"
text s
wait_for "no agent in this session, press y to copy" "💬 is anybody here"

step "an agent that starts later gets the review"
hire late "$repo"
late=$hired
wait_for "send → 1 agent"
text s
wait_for "sent 1 comment to late"
got late "a.go:20" "is anybody here"

step "with one agent here and one that moved away, s sends to the one that is here"
tell late "cd $work/home"
tell late idle
text t
wait_for "no agent works here"
hire near "$repo"
wait_for "waiting for the first turn" "send → 2 agents"
text u
wait_for "Changes (1)"
goto 20 "// a new twenty"
comment "for the near one"
text s
wait_for "sent 1 comment to near"
got near "a.go:20" "for the near one"
! file_has "$work/late.in" "for the near one" || fail "the agent that moved away got the review"
quit
