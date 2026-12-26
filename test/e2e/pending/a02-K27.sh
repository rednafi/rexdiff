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

# K27: an agent in a subdirectory of the parent gets "lib.go", which is not in its
# directory and not in the parent. "../edited/lib.go" and the full path are right.
step "an agent in a subdirectory of the parent gets a path that it can open"
sub_edit
hire docs-agent "$sup/docs"
start "$sup" -config "$config" -agent docs-agent
resize 50 30
wait_for "▶ sup " "sup/edited"
keys down enter
wait_review
wait_header lib.go
text "]c"
text "where is it"
keys enter
wait_for "💬 where is it"
text s
wait_for "docs-agent" "opened beside"
keys enter
wait_for "sent 1 comment to docs-agent"
poll "the review does not arrive" file_has "$work/docs-agent.in" "where is it"
file_has "$work/docs-agent.in" "edited/lib.go:3" || fail "the path is $(grep lib.go "$work/docs-agent.in")"
quit
