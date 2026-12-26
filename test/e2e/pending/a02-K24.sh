#!/bin/sh
. "$(dirname "$0")/../lib.sh"

sup=$work/bugs/sup
mkdir -p "$sup/docs"
git init -q -b main "$work/bugs/lib"
(
	cd "$work/bugs/lib"
	printf 'package lib\n\nvar L = 1\n' > lib.go
	git add . && git commit -qm "start the lib"
	cd "$sup"
	git init -q -b main
	echo doc > docs/d.md
	for name in edited moved; do
		cp -R "$work/bugs/lib" "$name"
		printf '[submodule "%s"]\n\tpath = %s\n\turl = ../lib\n' "$name" "$name" >> .gitmodules
	done
	git add . && git commit -qm "add the submodules"
	git submodule --quiet init
	git submodule --quiet absorbgitdirs
	git -C moved commit -qm "move on" --allow-empty
) > /dev/null 2>&1 || fail "git cannot create the submodules"
sub_edit() { printf 'package lib\n\nvar L = 2\n' > "$sup/edited/lib.go"; }

# K24: a commit in the picked submodule hides its unsent comments.
step "a comment in a submodule stays on the screen after a commit there"
sub_edit
start "$sup/edited" -config "$config"
resize 150 30
wait_header lib.go
text "]c"
text "still here"
keys enter
wait_for "💬 still here"
git -C "$sup/edited" commit -qam "commit it"
wait_for "Changes (0)"
wait_for "💬 still here"
quit
