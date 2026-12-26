#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N3: the guide says to drag the line between the diff and the file list, but
# the line does not move if the list is at the bottom or at the top.
step "a drag on the line above the file list resizes the list"
start "$repo" -config "$config"
resize 150 30
wait_for "Changes (5)"
text p
until_screen eval 'shows "Changes (5)" && [ "$(line_of "Changes (5)")" -gt 15 ]'
y=$(($(line_of "Changes (5)") - 1))
mouse 0 20 "$y" M
mouse 32 20 $((y - 5)) M
mouse 0 20 $((y - 5)) m
wait_seconds=5
until_screen eval 'shows "Changes (5)" && [ "$(line_of "Changes (5)")" -eq '$((y - 4))' ]'
