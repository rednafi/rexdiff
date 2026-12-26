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

# N4: diff/comment.go:149. EndingAt wants the last line of the range, so
# the line has a mark and no comment when the end of the range is gone.
step "a stale range shows its text when the file is now shorter"
review n4
goto 4
text vjjcrange
keys enter
wait_for "💬 range"
printf 'package a\n\nfunc A() int {\n}\n' > "$work/n4/a.go"
wait_gone "x := 2"
goto 1
wait_line "●" "}"
wait_for "💬 stale range"
