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

# N1: a saved comment shows one line of its text, cut at the edge of the pane,
# although the comment box wraps the same text.
step "a long comment shows whole under its code in a narrow pane"
goto 60
text c
text "this comment is long enough to need two lines in a narrow pane COMMENTEND"
keys enter
wait_for "💬 this comment" "COMMENTEND"
