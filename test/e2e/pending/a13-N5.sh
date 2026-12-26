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

# N5: tui/overlay.go:470. The tag follows the text, so the row cuts it.
step "the list says that a long comment is stale"
review n5
goto 4
comment "a long comment that a person types"
text e
text " without a new line, and that goes on past the width of the list"
keys enter
wait_for "comment updated"
printf 'package a\n\nfunc A() int {\n\ty := 3\n\treturn y\n}\n' > "$work/n5/a.go"
wait_for "y := 3" "💬 stale"
goto 1
text l
wait_line "▶ a.go:4  a long comment" stale
