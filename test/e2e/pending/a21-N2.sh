#!/bin/sh
. "$(dirname "$0")/../lib.sh"

keyrepo=$work/keyrepo
mkdir -p "$keyrepo"
cd "$keyrepo"
git init -q -b main
printf 'package a\n\nvar A = 1\n' > a.go
git add . && git commit -qm first
cp -R "$keyrepo" "$work/clean"
cp -R "$keyrepo" "$work/deep"
printf 'package a\n\nvar A = 2\n' > a.go
deep=internal/very/long/path/of/a/package/that/is/usual/in/go/repositories
mkdir -p "$work/deep/$deep"
echo "package h" > "$work/deep/$deep/handler_test.go"
cd "$root"

# N2: on a pane of 80 columns, the bottom line does not name ?, the only way
# to find the other keys.
step "the bottom line names ? on a narrow pane"
start "$keyrepo" -config "$config"
resize 80 30
wait_for "Changes (1)" "c comment"
wait_for "? all keys"
leave
