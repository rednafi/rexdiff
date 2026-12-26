#!/bin/sh
# Section 4: the last turn, with several agents.
. "$(dirname "$0")/lib.sh"

begin() { start_turn "$1" "$crew"; }

# age prints the seconds in the header, for example 3 for "pi · 3s ago".
age() { printf '%s\n' "$screen" | sed -n '1s/.* · \([0-9]*\)s.*/\1/p'; }

open_crew() {
	start "$@"
	resize 150 24
}

# new_crew makes a repository with one commit and one uncommitted file. The
# directory lib in it is a repository of its own.
new_crew() {
	rm -rf "$crew"
	mkdir -p "$crew/sub" "$crew/lib"
	for d in "$crew/lib" "$crew"; do
		git -C "$d" init -q -b main
		echo old > "$d/old.txt"
		git -C "$d" add old.txt
		git -C "$d" commit -qm first
	done
	echo dirty > "$crew/dirty.txt"
}
crew=$work/crew
new_crew

step "t says that no agent works here, until one comes"
hire nest "$crew/lib" pi idle # a repository in crew is not crew
nest=$hired
open_crew "$crew" -config "$config"
text t
wait_for "no agent works here" "send → 2 agents"
hire al "$crew/sub" claude-code idle
al=$hired
wait_for "waiting for the first turn" "send → 3 agents"

step "an agent works here only while its directory is here"
tell al "cd $work/home"
tell al idle
wait_for "no agent works here"
tell al "cd $crew/sub"
tell al idle
wait_for "waiting for the first turn"

step "the last turn shows live, with the agent and its time"
begin al
echo 1 > "$crew/one.txt"
wait_for "● claude-code working · " "Changes (1)" "A one.txt"
until_screen eval '[ "$(age)" -ge 2 ]'

step "a turn goes on after a sub-agent stops and the agent waits for an answer"
tell al "sub working"
tell al "sub idle"
tell al working # a new turn, if the sub-agent ended this one
tell al blocked
wait_for "claude-code waits for you"
tell al working
echo 2 > "$crew/two.txt"
wait_for "● claude-code working" "Changes (2)" "A two.txt"
until_screen eval '[ "$(age)" -ge 5 ]'
end_asked=$(date +%s)
tell al done
wait_for " claude-code · " "s ago" "Changes (2)" "A one.txt" "A two.txt"
[ "$(age)" -le $(($(date +%s) - end_asked + 1)) ] || fail "the time does not count from the end of the turn"
wait_gone "●"

step "a turn without changes keeps the turn before it"
begin al
tell al idle
old=$(age)
until_screen eval '[ "$(age)" -ge $((old + 2)) ]' # an empty turn would show by now
wait_for "s ago" "Changes (2)" "A one.txt" "A two.txt"

step "the next turn replaces it, a commit of the agent stays in it, and changes that it takes back leave it"
begin al
rm "$crew/old.txt"
echo 3 > "$crew/three.txt"
git -C "$crew" add old.txt three.txt
git -C "$crew" commit -qm "by the agent"
wait_for "● claude-code working" "Changes (2)" "D old.txt" "A three.txt"
git -C "$crew" reset -q --hard HEAD~1
wait_for "● claude-code working" "Changes (0)" "no changes"
tell al idle
wait_for "s ago" "no changes"

step "the turn of two agents ends when both rest"
hire bo "$crew" codex
bo=$hired
wait_for "send → 4 agents"
begin al
echo 5 > "$crew/five.txt"
tell bo working
poll "bo does not work" is_in_state "$bo" working
tell al idle
poll "al does not rest" is_in_state "$al" idle
tell al working # a new turn, if al ended this one
poll "al does not work" is_in_state "$al" working
echo 6 > "$crew/six.txt"
wait_for "● claude-code working" "Changes (2)" "A five.txt" "A six.txt"
tell al idle
tell bo idle
wait_for " claude-code · " "s ago" "Changes (2)"

step "the turn ends when the agent closes"
begin bo
echo 7 > "$crew/seven.txt"
wait_for "● codex working" "Changes (1)" "A seven.txt"
dismiss "$bo"
wait_for " codex · " "s ago" "A seven.txt" "send → 3 agents"

step "the last turn is still there after a restart"
quit
open_crew "$crew" -config "$config" -scope last-turn
wait_for "Changes (1)" "A seven.txt" "send → 3 agents"
wait_gone "ago" "working"

step "a turn that began while rexdiff was closed does not mix with the saved one"
quit
tell al working
poll "al does not work" is_in_state "$al" working
echo 8 > "$crew/eight.txt"
open_crew "$crew" -config "$config" -scope last-turn
wait_for "the last turn started before rexdiff could snapshot it"
wait_gone "A seven.txt"
tell al idle

step "in a repository below the agent beside rexdiff, its own agent goes first"
outer=$block
log=$work/inner.log # so that begin waits for this rexdiff
open_crew "$crew/lib" -config "$config" -scope last-turn -agent al
wait_for "waiting for the first turn" "send → 3 agents"
tell al working # this does not hide the turn of nest
begin nest
echo 1 > "$crew/lib/nest.txt"
wait_for "● pi working" "Changes (1)" "A nest.txt"
tell nest idle
wait_for " pi · " "s ago"

step "without an agent of its own, the one beside rexdiff counts"
tell al idle
poll "al does not rest" is_in_state "$al" idle
dismiss "$nest"
wait_for "send → 2 agents"
begin al
echo 2 > "$crew/lib/above.txt"
wait_for "● claude-code working" "Changes (1)" "A above.txt"
tell al idle
wait_for " claude-code · " "s ago"

step "a second rexdiff and a program without a name do not count as agents"
inner=$block
block=$outer
wait_for "send → 2 agents"
hire anon "$crew" ""
anon=$hired
hire cy "$crew"
wait_for "send → 3 agents" # only cy is new
dismiss "$anon"
dismiss "$hired"
wait_for "send → 2 agents"
block=$inner
quit
block=$outer
log=$work/log

step "a turn that starts right after a write shows a note"
begun() { grep 'msg="turn start"\|msg="turn raced"' "$log"; }
# race starts a turn within a second of a write, if the machine is fast enough.
race() {
	tell al idle
	turns0=$(begun | wc -l)
	date >> "$crew/raced.txt"
	tell al working
	poll "no turn begins" eval '[ "$(begun | wc -l)" -gt "$turns0" ]'
	begun | tail -n 1 | grep -q raced
}
i=0
until race; do
	i=$((i + 1))
	[ $i -lt 20 ] || fail "no turn of 20 counts as a race"
done
wait_for "the last turn started before rexdiff could snapshot it" "Changes (0)"
quit

step "a turn from before rexdiff does not show, the next one does"
open_crew "$crew" -config "$config"
wait_for "send → 2 agents"
echo early > "$crew/early.txt"
wait_for "early.txt"
tell al idle
begin al
text t
wait_for "Changes (0)"
echo late > "$crew/late.txt"
wait_for "● claude-code working" "Changes (1)" "A late.txt"
quit
dismiss "$al"
