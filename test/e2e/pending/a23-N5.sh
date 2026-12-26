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

# N5: below 80 columns, the header cuts the base branch, the picked commit and
# the turn, so the pane does not say what the diff compares.
step "a pane of 70 columns names the base branch"
text b
wait_for "vs main"
