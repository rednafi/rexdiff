#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N1: the list of agents ignores the keys of down and up. It always moves
# with j and k, also if the settings give these to up and down. The lists
# of comments and commits use the keys of the settings.
step "the moved keys move in the list of agents"
hire agent2 "$repo" claude
start "$repo" -config '{"keybindings": {"down": ["k"], "up": ["j"]}}'
resize 150 24
wait_for "send → 2 agents"
text kc
text note
keys enter
wait_for "💬 note"
text s
wait_for "send to which agent?" "▶ 1  agent"
text k
wait_for "▶ 2  agent2"
keys escape
discard
