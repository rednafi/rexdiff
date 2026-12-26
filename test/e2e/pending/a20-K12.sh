#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# K12: alt+E, and also ctrl+E, alt+? and ctrl+?, are accepted, the bottom
# line shows them, and they do nothing. A setting must work or be refused.
step "a key with ctrl or alt and Shift works, or the settings refuse it"
for pair in "alt+E alt+shift+e" "ctrl+E ctrl+shift+e" "ctrl+? ctrl+shift+/" "alt+? alt+shift+/"; do
	c="{\"keybindings\": {\"goto-line\": [\"${pair% *}\"]}}"
	"$bin" -check -config "$c" 2> /dev/null || continue
	start "$repo" -config "$c"
	resize 150 24
	wait_for "Changes (5)"
	keys "${pair#* }"
	wait_for "go to line"
	keys escape
	wait_gone "go to line"
	quit
done
