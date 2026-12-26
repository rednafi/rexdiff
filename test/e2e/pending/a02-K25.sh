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

# K25: an open rexdiff does not say that a submodule changed.
step "an open rexdiff says that a submodule has changes"
git -C "$sup/edited" checkout -q .
start "$sup" -config "$config"
resize 150 30
wait_header moved
sub_edit
wait_for "changes in submodules"
quit
