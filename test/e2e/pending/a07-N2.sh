#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N2: a double click on a fold opens it, and also puts a word of the opened
# code in the clipboard, in place of what the user had there.
step "a double click on a fold does not touch the clipboard"
start "$repo" -config "$config"
resize 150 30
click "M long.txt"
wait_header long.txt
echo mine > "$work/clip"
clicks 0 "⋯ 32 unmodified lines" 2
wait_for "line 20"
goto 20 "line 20"
file_is "$work/clip" mine || fail "the clipboard holds $(cat "$work/clip")"
