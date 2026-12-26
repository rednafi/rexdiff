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

# N7: tui/jump.go:141. The Files tab still has the old list.
step "enter on a comment of a renamed file says that the file is gone"
review n7
text 2
wait_for "Files (3)"
text 1
goto 4
comment fix
git -C "$work/n7" mv a.go z.go
wait_for "a.go → z.go"
text l
wait_for "▶ a.go:4  fix  stale"
keys enter
wait_for "no such file: a.go"
