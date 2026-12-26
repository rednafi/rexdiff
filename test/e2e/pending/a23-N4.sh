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

# N4: with a comment, the row of a file in a narrow list loses the name first
# and keeps the line counts.
step "a file with a comment keeps its short name in the list of a narrow pane"
text "/a.go"
wait_line "▶ a.go"
keys enter
wait_header a.go
text "]c"
text note
keys enter
wait_for "💬 note" "●1"
wait_line "M a.go" "●1"
