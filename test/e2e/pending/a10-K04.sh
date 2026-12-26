#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# begin NAME starts a turn, and returns when rexdiff has its first snapshot.
# rexdiff drops a turn that starts within a second of a write, so all files
# get an old time first.
begin() {
	find "$crew" -name .git -prune -o -exec touch -t 202001010000 {} +
	start_turn "$1"
}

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

# time: BUG=N1 sh /tmp/swarm2/run.sh /tmp/swarm2/a10/bugs.sh /tmp/swarm2/a10/co

# K4, new fact: the turn of an agent that stops in its shell never ends.
new_crew
step "the turn ends when the agent stops and its shell stays"
mkfifo "$work/sh1.ctl"
hired=$(rex run -s "$session" --cwd "$crew" --label sh1 --shell=none --focus=false --json -- \
	/bin/sh -c "'$work/fake-agent' sh1 codex idle; exec cat" | jq -r '.block_ids[0]')
open_crew "$crew" -config "$config" -scope last-turn
wait_for "send → 2 agents"
begin sh1
echo 1 > "$crew/one.txt"
wait_for "● codex working"
tell sh1 exit
wait_for "s ago"
quit
dismiss "$hired"
