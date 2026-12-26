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

# K35: the box below a tall comment opens off the screen.
step "the box of a second comment shows below a tall comment"
resize 150 15
click "line 3"
text c
{ printf '\033[200~'; numbered row 1 20; printf '\033[201~'; } | rex send -s "$session" -b "$block"
keys enter
wait_for "💬 row 1"
text c
text second
wait_for "│ second"
