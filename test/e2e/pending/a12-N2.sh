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

# N2: a comment from an unchanged line up to a removed line does not show.
step "a comment on lines selected upward onto a removed line shows"
click "line 3"
text vkkc
text "from below"
wait_for "│ from below"
keys enter
wait_for "💬 from below"
text d
wait_gone "💬 from below"
