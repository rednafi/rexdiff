#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# review NAME makes a repository with changes and opens rexdiff in it.
review() {
	mkdir -p "$work/$1"
	cd "$work/$1"
	git init -q -b main
	printf 'package a\n\nfunc A() int {\n\treturn 1\n}\n' > a.go
	printf '# Title\n\nSome text.\n\nMore.\n' > b.md
	numbered line 1 40 > c.txt
	git add . && git commit -qm first
	printf 'package a\n\nfunc A() int {\n\tx := 2\n\treturn x\n}\n' > a.go
	printf '# Title\n\nSome new text.\n\nMore.\n' > b.md
	numbered new 1 40 > c.txt
	cd "$root"
	start "$work/$1" -config "$config"
	resize 130 20
	wait_for "Changes (3)" "x := 2"
}

# K2: tui/mouse.go:409. The click scrolls the list, so the second click
# at the same place is on another row.
step "a second click in a scrolled list opens the comment that it hits"
review k2
text ff
for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14; do
	goto "$i"
	text "cnote $i."
	keys enter
done
wait_for "note 14."
text l
keys pagedown
wait_for "▶ c.txt:14  note 14."
set -- $(at "c.txt:8  note 8.")
mouse 0 "$1" "$2" M
mouse 0 "$1" "$2" m
wait_for "▶ c.txt:8  note 8."
mouse 0 "$1" "$2" M
mouse 0 "$1" "$2" m
wait_gone "Comments ("
wait_cursor "new 8"
