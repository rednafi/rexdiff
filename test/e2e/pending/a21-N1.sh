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

# N1: with the help open, the bottom of the screen keeps the keys of the
# diff while the comment box is open. There they type text. The keys that
# save and cancel do not show.
step "the comment box shows its keys while the help is open"
start "$keyrepo" -config "$config"
resize 150 30
wait_for "Changes (1)" "a.go  +1 -1"
text "?"
wait_for "pick commits"
text "]c"
wait_for "✎ a.go:3" "enter save" "esc cancel"
keys escape
leave
