#!/bin/sh
. "$(dirname "$0")/../lib.sh"

reading=$work/reading-bugs
mkdir -p "$reading"
cd "$reading"
git init -q -b main
numbered line 1 80 > a.txt
git add . && git commit -qm first
{ echo top; numbered line 2 79; echo last; } > a.txt
printf 'needle %s needle END\nz\n' "$(printf '%300s' '' | tr ' ' w)" > b.txt
printf 'if x {\n\treturn 1\n}\n' > c.go
{ echo "# Doc" && echo && numbered word 1 40 | tr -d ' ' | tr '\n' ' '; } > d.md
cd "$root"

# K32: a copy over a fold copies the text of the fold row, not the hidden lines.
step "a drag over a fold copies the hidden lines"
start "$reading" -config "$config"
resize 120 24
wait_for "⋯ 72 unmodified lines"
rm -f "$work/clip"
drag "line 4" "line 77"
wait_for copied
poll "the clipboard has no line 77" file_has "$work/clip" "line 4" "l"
file_has "$work/clip" "line 20" || fail "the clipboard has: $(cat "$work/clip")"
quit
