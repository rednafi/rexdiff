#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N2: "ago" counts from the start of the turn, not from its end. A turn of
# ten minutes that ends now shows "pi · 10m0s ago".
step "t says how long ago the turn ended"
start "$repo" -config "$config"
resize 150 30
wait_for "Changes (5)" "send → 1 agent"
text t
wait_for "waiting for the first turn"
turns0=$(grep -c 'msg="turn start"' "$work/log" || true)
tell agent working
poll "rexdiff does not start the turn" eval '[ "$(grep -c "msg=\"turn start\"" "$work/log")" -gt "$turns0" ]'
echo x > "$repo/turn.txt"
# The turn takes 10 s, so that a slow machine cannot hide the difference.
until_screen eval 'printf "%s\n" "$screen" | grep -Eq "pi working · 1[0-9]s"'
tell agent idle
wait_for "s ago"
printf '%s\n' "$screen" | grep -Eq 'pi · [0-9]s ago' || fail "the turn ended now, but the header counts from its start"
rm "$repo/turn.txt"
text u
wait_for "Changes (5)"
quit
