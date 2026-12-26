#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# numbers FROM TO [COLUMN] drags over the line numbers, from the line with
# FROM to the line with TO. The same line twice is a click. COLUMN is in the
# old numbers by default.
numbers() {
	wait_for "$1" "$2"
	set -- "$(line_of "$1")" "$(line_of "$2")" "${3:-4}"
	mouse 0 "$3" "$1" M
	mouse 32 "$3" "$2" M
	mouse 0 "$3" "$2" m
}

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

# N6: the open box of the old side moves below the new line when split view
# turns off because the pane gets narrow.
step "the box stays below its removed line when split view gets too narrow"
resize 220 30
text "|"
wait_line "line 2" "new 2"
numbers "new 2" "new 2"
wait_for "✎ code.txt:2 (removed)"
resize 150 30
wait_cursor "line 2"
keys escape
wait_gone "enter save"
