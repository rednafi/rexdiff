#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# The agent of lib.sh goes, because some steps need none.
rex run -s "$session" --cwd "$work" --shell=none --focus=false -- /bin/cat > /dev/null
dismiss "$agent"

# rexdiff finds rex in REX_BIN_DIR. The rex there waits before it lists the
# agents or pastes while the file hold-list or hold-paste exists. Paste N and
# the ones after it fail if the file fail-paste holds N.
mkdir -p "$work/slow"
cat > "$work/slow/rex" << EOF2
#!/bin/sh
case "\$*" in
*session.list_blocks*)
	while [ -e "$work/hold-list" ]; do sleep 0.05; done ;;
*block.event*)
	echo paste >> "$work/pastes"
	while [ -e "$work/hold-paste" ]; do sleep 0.05; done
	if [ -e "$work/fail-paste" ] && [ "\$(wc -l < "$work/pastes")" -ge "\$(cat "$work/fail-paste")" ]; then
		echo "Error: no paste today" >&2
		exit 1
	fi ;;
esac
exec "$REXDIFF_REX" "\$@"
EOF2
cat > "$work/slow/rexdiff" << EOF2
#!/bin/sh
REX_BIN_DIR="$work/slow" exec "$bin" "\$@"
EOF2
chmod +x "$work/slow"/*
bin=$work/slow/rexdiff

mono=$work/mono # an agent can work above the repository
svc=$mono/svc
git init -q -b main "$svc"
mkdir "$svc/sub"
printf 'same\nold\nend\n' > "$svc/a.txt"
echo gone > "$svc/$(printf 'tab\there.txt')"
numbered line 1 9 > "$svc/sub/f.txt"
git -C "$svc" add . && git -C "$svc" commit -qm first
printf 'same\n\tnew "q" \\ <&>\nend\n' > "$svc/a.txt"
rm "$svc/$(printf 'tab\there.txt')"

# K4: Rex keeps the status of an agent that stopped. s must not paste the
# review into the shell that runs in its place.
step "s does not send to the shell after the agent stops"
cat > "$work/stops" << EOF2
#!/bin/sh
stty -icanon -echo min 1 time 0
/bin/sh -c 'printf "\033]7501;state=idle:app=sh1\007"; read -r line'
echo "the shell is back"
exec cat >> "$work/shell.in"
EOF2
chmod +x "$work/stops"
stops=$(rex run -s "$session" --cwd "$svc" --label sh1 --shell=none --focus=false --json -- "$work/stops" | jq -r '.block_ids[0]')
poll "the agent reports no status" is_in_state "$stops" idle
rex send-key -s "$session" -b "$stops" enter
back() { rex capture -s "$session" -b "$stops" | grep -q "the shell is back"; }
poll "the agent does not stop" back
start "$svc" -config "$config"
resize 150 30
wait_for "Changes (2)" "send →"
goto 1 same
comment "not for a shell"
text s
wait_for "press y to copy" "💬 not for a shell"
discard
dismiss "$stops"
