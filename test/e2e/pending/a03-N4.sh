#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N4: git cannot read the old version of a.go. rexdiff takes it as empty and
# shows each line of the file as new.
step "a file with a lost old version does not show as all new"
lost=$work/lost
cp -R "$repo" "$lost"
object=$(git -C "$lost" rev-parse HEAD:a.go)
rm -f "$lost/.git/objects/$(printf %.2s "$object")/${object#??}"
start "$lost"
resize 150 30
wait_for "Changes (5)" "README.md"
text f
wait_header a.go
wait_gone "a.go  +6 -0"
quit
