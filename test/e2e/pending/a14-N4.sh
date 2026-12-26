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

# N4: in a pane of 80 columns, the label that Rex gives a pane takes the
# place of the mark of the agent beside rexdiff.
step "the list of agents marks the agent beside rexdiff in a narrow pane"
hire low "$svc/sub"
low=$hired
hire claude-code "$svc"
rex block rename "$hired" "" -s "$session"
start "$svc" -agent "$hired" -config "$config"
resize 80 30
wait_for "Changes (2)"
goto 1 same
comment narrow
text s
wait_for "send to which agent?"
wait_line "▶ 2" "opened beside"
keys escape
discard
