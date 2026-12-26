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

# N3: a long path pushes the keys of the comment box off the bottom line.
step "the comment box shows its keys for a file with a long path"
start "$work/deep" -config "$config"
resize 80 30
wait_for "Changes (1)" "package h"
text "]c"
wait_for "✎" "enter save" "esc cancel"
keys escape
leave
