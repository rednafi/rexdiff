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

# N4: the diff cuts a long comment at the edge of the pane.
step "all the text of a long comment shows in the diff"
click "line 3"
text c
text "start $(printf '%40s' '' | sed 's/ /word /g')finish"
wait_for "│ start word" "finish"
keys enter
wait_for "💬 start word" "finish"
text d
wait_gone "💬"
