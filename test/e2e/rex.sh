#!/bin/sh
# What rexdiff reads from Rex.
. "$(dirname "$0")/lib.sh"

shape() { jq -c '[paths | map(if type == "number" then 0 else . end)] | unique'; }

# same_shape NAME fails if the JSON on stdin lacks a key of
# test/testdata/rex/NAME, which the fake rex of the Go tests prints.
same_shape() {
	got=$(shape)
	want=$(shape < "$root/test/testdata/rex/$1")
	missing=$(jq -nc --argjson got "$got" --argjson want "$want" '$want - $got')
	[ "$missing" = "[]" ] || fail "rex output lacks the keys $missing of $1"
}

step "rex prints JSON in the shapes that the fake rex of the Go tests records"
rex api call -s "$session" session.list_blocks '{}' | jq '.blocks[0]' | same_shape block.json
rex session inspect "$session" --json | same_shape session.json
rex block inspect agent -s "$session" --json | same_shape inspect.json
rex block call -s "$session" -b "$agent" process | same_shape process.json
rex block call -s "$session" -b "$agent" program_status | same_shape status.json

step "rex events prints a change of the status in the recorded shape"
"$REXDIFF_REX" --autostart=false events -s "$session" --json > "$work/events" 2> /dev/null &
at_exit "kill $!"
# Rex sends no event before the stream starts. So report states until one
# arrives.
status_event() {
	tell agent working
	tell agent idle
	grep -q program_status_changed "$work/events"
}
poll "rex events shows no status change" status_event
grep -m 1 program_status_changed "$work/events" | same_shape event.json
