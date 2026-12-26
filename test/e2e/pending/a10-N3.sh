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

# N3: the header counts a program that reports a state but no app name. The
# send does not, so the review goes to an agent in another directory.
new_crew
step "the header counts only the agents that can get a review"
open_crew "$crew" -config "$config"
wait_for "send → 1 agent"
hire anon "$crew" "" idle
anon=$hired
hire al "$crew" claude-code idle # an event after the one of anon
wait_for "send → 2 agents"
quit
dismiss "$anon"
dismiss "$hired"
