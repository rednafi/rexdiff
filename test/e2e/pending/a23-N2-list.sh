#!/bin/sh
. "$(dirname "$0")/../lib.sh"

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

# N2, in the list of the comments.
step "l shows the line and the text of a comment on a deep path in a narrow pane"
goto 60
comment "say why"
text l
wait_line "▶" ":60" "say why"
