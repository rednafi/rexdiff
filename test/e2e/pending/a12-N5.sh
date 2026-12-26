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

# N5: a paste into a box that is scrolled away does not show the box.
step "a paste brings the box back after a scroll"
resize 150 10
click "line 3"
text c
text typed
wait_for "│ typed"
scroll_away() {
	mouse 65 20 5 M
	capture
	lacks "│ typed"
}
poll "the box does not scroll away" scroll_away
printf '\033[200~ and pasted\033[201~' | rex send -s "$session" -b "$block"
wait_for "│ typed and pasted"
keys escape
resize 150 30
keys home
wait_for "@@ -1,5 +1,5 @@"
