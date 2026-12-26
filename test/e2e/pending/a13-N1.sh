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

# N1: tui/comments.go:62. The comment has no pane that shows it, so e
# only says "the line of the comment does not show".
step "e in the list edits a comment after the agent commits the file"
review n1
goto 4
comment "fix this"
git -C "$work/n1" commit -qam done
wait_for "no changes"
text l
wait_for "▶ a.go:4  fix this" "e edit"
text e
wait_for "enter save" "│ fix this"
