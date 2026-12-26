#!/bin/sh
. "$(dirname "$0")/../lib.sh"

notes=$work/notes
mkdir "$notes"
cd "$notes"
git init -q -b main
numbered line 1 40 > code.txt
printf 'a\0b' > data.bin
printf '%300s\n' '' | tr ' ' w > wide.txt
git add . && git commit -qm first
{ echo "line 1"; echo "new 2"; numbered line 3 37; echo "new 38"; numbered line 39 40; } > code.txt
printf 'a\0c' > data.bin
printf '%300s end\n' '' | tr ' ' w > wide.txt
cd "$root"
start "$notes" -config "$config"
resize 150 30
wait_for "Changes (3)" "⋯ 29 unmodified lines"

# N3: a drag below the pane scrolls on after the last line, until only that
# line shows.
step "a drag below the pane stops at the end of the file"
resize 150 10
keys home
mouse 0 4 "$(line_of "line 1")" M
i=0
while [ $i -lt 30 ]; do
	mouse 32 4 "$rows" M
	i=$((i + 1))
done
wait_cursor "line 40"
wait_for "line 39"
mouse 0 4 "$rows" m
wait_for "enter save"
keys escape
wait_gone "enter save"
