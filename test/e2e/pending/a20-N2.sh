#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N2: if another action takes Home, the help drops End too, although End
# still works. If another action takes End, the help says that Home is
# "top/bottom".
step "the help keeps End if another action takes Home"
start "$repo" -config '{"keybindings": {"comment": ["home"]}}'
resize 220 24
wait_for "Changes (5)" "Home comment"
keys end
wait_cursor "- two"
text "?"
wait_for "pick commits"
until_screen eval 'lists "End bottom" || lists "end bottom"'
text "?q"
poll "q does not quit" stopped
