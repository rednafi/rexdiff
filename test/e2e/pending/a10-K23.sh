#!/bin/sh
. "$(dirname "$0")/../lib.sh"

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

# K23: rexdiff does not see that an agent moves to another directory.
new_crew
step "an agent that moves away works here no more"
hire al "$crew" claude-code idle
open_crew "$crew" -config "$config" -scope last-turn
wait_for "send → 2 agents" "waiting for the first turn"
tell al "cd $work/home"
tell al idle
wait_for "no agent works here"
quit
dismiss "$hired"
