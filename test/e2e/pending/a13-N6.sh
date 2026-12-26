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

# N6: tui/comments.go:21. Nothing sets the items again after a reload.
step "the open list marks a comment that turns stale"
review n6
goto 4
comment fix
goto 1
text l
wait_for "▶ a.go:4  fix"
printf 'package a\n\nfunc A() int {\n\ty := 3\n\treturn y\n}\n' > "$work/n6/a.go"
wait_for "y := 3"
wait_for "▶ a.go:4  fix  stale"
