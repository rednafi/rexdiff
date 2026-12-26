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

# N5: on the Files tab, the bottom line offers ]/[ and |, which work only on
# the Changes tab.
step "the bottom line of the Files tab names only keys that work there"
start "$keyrepo" -config "$config"
resize 150 30
wait_for "Changes (1)"
text 2
wait_for "Files (1)" "c comment"
wait_gone "next/prev change" "side by side"
leave
