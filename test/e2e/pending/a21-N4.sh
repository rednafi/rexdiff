#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# badge checks that the last line starts with a message, other than the one
# of U, which each step uses to replace an older message.
badge() {
	line=$(printf '%s\n' "$screen" | tail -n 1)
	case $line in " no new version"* | " c comment"* | " ") return 1 ;; esac
}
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

# N4: without changes, ] [ f F and tab do nothing and do not say why.
step "] [ f F and tab say that there are no changes"
start "$work/clean" -config "$config"
resize 150 30
wait_for "Changes (0)"
for key in "]" "[" f F tab; do
	text U
	wait_for "no new version to install"
	case $key in tab) keys tab ;; *) text "$key" ;; esac
	until_screen badge
done
leave
