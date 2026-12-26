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

# N1: a drag or a v selection that ends on a fold or a header opens no box.
step "a selection that ends on a fold still takes a comment"
numbers "line 4" "⋯ 29 unmodified lines"
wait_for "enter save" "✎ code.txt:4-"
keys escape
wait_gone "enter save"
click "line 4"
text vjjc
wait_for "enter save"
keys escape
wait_gone "enter save"
