#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# new_repo DIR makes a repository with one new file, in.txt.
new_repo() {
	mkdir -p "$1"
	git -C "$1" init -q -b main
	echo new > "$1/in.txt"
}

# open_list DIR FLAGS... starts rexdiff above several repositories.
open_list() {
	start "$@"
	resize 50 20
	wait_for "repository to review"
}

ws=$work/bugs
for i in $(numbered "" 10 39); do mkdir -p "$ws/svc-$i/.git"; done
rm -r "$ws/svc-18"
new_repo "$ws/svc-18"

# K2: the first click scrolls the list, so the second one hits another row.
step "two clicks at one place in a scrolled list open that repository"
open_list "$ws" -config "$config"
wheel 65 svc-10 14
wait_cursor svc-24
set -- $(at svc-18)
mouse 0 "$1" "$2" M
wait_cursor svc-18
mouse 0 "$1" "$2" M
until_screen shows "in.txt"
quit
