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

# N2: the Files tab says "could not read this file" for each submodule.
step "the files list says that a submodule is a submodule"
start "$sup" -config "$config"
resize 150 30
wait_header moved
text 2
wait_for "Files (4)"
click "  edited"
wait_header edited
wait_for "Subproject commit"
wait_gone "could not read this file"
quit
