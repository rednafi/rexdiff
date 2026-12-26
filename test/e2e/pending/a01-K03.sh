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

# K3: the cursor keeps its row number, so Enter opens a worse match.
step "the filter puts the cursor on the best match"
open_list "$ws" -config "$config"
keys down down down
wait_cursor svc-13
text svc-3
wait_gone svc-29
until_screen on_line "▶ svc-30"
quit
