#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# colors prints the screen with its escape sequences.
colors() { rex capture -s "$session" -b "$block" --format=vt | tail -n "$rows"; }

narrow=$work/narrow
deep=internal/services/payments/authorization/handlers
mkdir -p "$narrow/$deep"
cd "$narrow"
git init -q -b main
numbered line 1 60 > "$deep/payment_authorization_handler_test.go"
echo old > a.go
git add . && git commit -qm first
{ numbered line 1 59; echo "the last line"; } > "$deep/payment_authorization_handler_test.go"
echo new > a.go
git remote add origin https://github.com/o/r.git
cd "$root"
start "$narrow" -config "$config"
resize 70 24
wait_for "Changes (2)" "payment_authorization_handler_test.go  +1 -1"

# N3: the highlight of the current file in the file list stops after the
# letter of the status, so nothing marks the name.
step "the file list highlights the name of the current file"
rex block call -s "$session" -b "$block" set_theme '{"background": "#ffffff", "foreground": "#111111"}' > /dev/null
text "/a.go"
wait_line "▶ a.go"
keys enter
wait_header a.go
esc=$(printf '\033')
poll "the name of the current file has no background" eval \
	'colors | grep -Eq "48;2;[0-9;]*m[^$esc]*a\.go"'
