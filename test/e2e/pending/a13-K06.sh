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

# K6: tui/comment.go:94. A path that is not in the diff counts as stale.
step "a comment is not stale after a commit of its line"
review k6
goto 4
comment fix
git -C "$work/k6" commit -qam done
wait_for "no changes"
text l
wait_for "▶ a.go:4  fix"
wait_gone stale
