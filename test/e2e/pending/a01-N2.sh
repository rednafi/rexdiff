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

two=$work/two
new_repo "$two/api"
new_repo "$two/web"

# N2: the header, the footer and the title do not name the repository.
step "the screen names the picked repository"
open_list "$two" -config "$config"
text web
wait_gone api
keys enter
wait_review
wait_for "Changes (1)" "in.txt"
until_screen shows web
quit
