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

# N1: the last turn mixes the turns that ran while rexdiff was closed.
new_crew
step "a turn that began while rexdiff was closed does not mix with the saved one"
hire al "$crew" claude-code idle
open_crew "$crew" -config "$config" -scope last-turn
wait_for "waiting for the first turn" "send → 2 agents"
begin al
echo 1 > "$crew/one.txt"
wait_for "● claude-code working" "A one.txt"
tell al idle
wait_for "s ago"
quit
tell al working
poll "al does not work" is_in_state "$hired" working
echo 2 > "$crew/two.txt"
open_crew "$crew" -config "$config" -scope last-turn
wait_for "send → 2 agents"
wait_gone "A one.txt"
wait_for "the last turn started before rexdiff could snapshot it"
quit
dismiss "$hired"
