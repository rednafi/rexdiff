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

# N4: the header says "working" while the agent waits for an answer.
new_crew
step "the header does not say working while the agent waits for an answer"
hire al "$crew" claude-code idle
open_crew "$crew" -config "$config" -scope last-turn
wait_for "send → 2 agents"
begin al
echo 1 > "$crew/one.txt"
wait_for "● claude-code working"
tell al blocked
wait_gone "claude-code working"
quit
dismiss "$hired"
