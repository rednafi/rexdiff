#!/bin/sh
# Section 2: the list of the submodules with changes, and the review of one of them.
. "$(dirname "$0")/lib.sh"

# pick NAME filters the list of repositories to one row and opens it.
pick() {
	text "$1"
	wait_line "› $1"
	keys enter
	resize 150 30
}

subs=$work/subs
super=$subs/super
mkdir -p "$super/docs" "$super/libs"
git init -q -b main "$subs/lib"
(
	cd "$subs/lib"
	printf 'package lib\n\nfunc L() int {\n\treturn 1\n}\n' > lib.go
	mkdir pkg && echo "package pkg" > pkg/p.go
	git add . && git commit -qm "start the lib"
	git remote add origin https://github.com/o/lib.git
	cd "$super"
	git init -q -b main
	echo doc > docs/d.md && echo top > top.txt && echo same > lib.go
	for name in clean edited moved nested never "new file" old quiet removed staged torn; do
		cp -R "$subs/lib" "libs/$name"
		printf '[submodule "%s"]\n\tpath = libs/%s\n\turl = ../lib\n' "$name" "$name" >> .gitmodules
	done
	git config -f .gitmodules submodule.quiet.ignore dirty
	cp -R "$subs/lib" libs/nested/deep
	printf '[submodule "deep"]\n\tpath = deep\n\turl = ../lib\n' > libs/nested/.gitmodules
	git -C libs/nested add . && git -C libs/nested commit -qm "add deep"
	git add . && git commit -qm "add the submodules"
	git submodule --quiet init
	git submodule --quiet absorbgitdirs
	git submodule --quiet deinit --force libs/never

	echo changed > top.txt
	git -C libs/edited checkout -qb feat
	echo "package pkg // committed" > libs/edited/pkg/p.go
	git -C libs/edited commit -qam "change pkg"
	printf 'package lib\n\nfunc L() int {\n\treturn 2\n}\n' > libs/edited/lib.go
	git -C libs/moved commit -qm "move on" --allow-empty
	echo deep > libs/nested/deep/deep.txt
	echo new > "libs/new file/new.txt"
	git mv libs/old libs/renamed && echo new > libs/renamed/new.txt
	echo "package quiet" > libs/quiet/lib.go
	rm -r libs/removed
	echo staged > libs/staged/lib.go && git -C libs/staged add .
	# A merge that moved the submodule on both sides leaves a conflict.
	id=$(git rev-parse :libs/torn)
	printf '0 %s\tlibs/torn\n160000 %s 1\tlibs/torn\n160000 %s 2\tlibs/torn\n160000 %s 3\tlibs/torn\n' \
		0000000000000000000000000000000000000000 "$id" "$id" "$id" | git update-index --index-info
	echo torn > libs/torn/lib.go
	# rexdiff shows new files also if git status does not.
	git config status.showUntrackedFiles no
) > /dev/null 2>&1 || fail "git cannot create the submodules"
hire super-agent "$super"

step "in a subdirectory, rexdiff lists the repository and its submodules with changes, and a filter finds one"
start "$super/docs" -config "$config" -agent super-agent
resize 50 30
wait_for "changes in submodules: what to review" "▶ super " "super/libs/edited" "super/libs/nested" \
	"super/libs/new file" "super/libs/renamed" "super/libs/staged" "super/libs/torn"
[ "$(printf '%s\n' "$screen" | grep -c super)" = 7 ] || fail "the list shows a submodule without changes"
text nothing
wait_for "no matches"
keys enter # nothing to open, so the list stays
keys ctrl+u
wait_gone nothing
pick edited
wait_for "Changes (1)" "lib.go  +1 -1" "send → 2 agents"

step "in a submodule, 2 shows its files and / finds them"
text 2
wait_for "Files (2)" "p.go"
text /top
wait_for "files 0"
keys escape
wait_gone "files 0"
text /
keys tab
text committed
wait_for "code 1" "1: package pkg // committed"
keys enter
wait_header pkg/p.go
text 1
wait_for "Changes (1)"

step "in a submodule, b and g show its own commits"
text b
wait_for "vs main" "Changes (2)" "p.go"
text g
wait_for "commits · 1 over main" "change pkg"
keys enter
wait_for "Changes (1)" "// committed"
text u
wait_header lib.go

step "in a submodule, t shows the turn of the agent beside rexdiff in the parent"
text t
wait_for "waiting for the first turn"
start_turn super-agent "$super/libs/edited"
echo "package lib" > "$super/libs/edited/turn.go"
tell super-agent idle
wait_for "Changes (1)" "turn.go  +1 -0"
rm "$super/libs/edited/turn.go"
text u
wait_header lib.go

step "in a submodule, s and y name the file from the directory of the agent"
text "]"
wait_cursor "return 1"
comment "note in the submodule"
text s
wait_for "send to which agent?" "▶ 2  super-agent" "opened beside"
keys enter
wait_for "sent 1 comment to super-agent"
poll "the agent did not get the path from its directory" file_has "$work/super-agent.in" \
	"libs/edited/lib.go:4" "note in the submodule"
comment "copied note"
text y
wait_for "copied 1 comment"
poll "the clipboard has no path from the agent" file_has "$work/clip" "libs/edited/lib.go:4" "copied note"

step "in a submodule, e opens its file and not the one of the parent"
text e
wait_for "opened lib.go"
poll "the editor does not open the file of the submodule" file_is "$work/edited" "-g $super/libs/edited/lib.go:4"

step "in a submodule, rexdiff reloads after an edit and after a commit"
echo "package lib" > "$super/libs/edited/more.go"
wait_for "Changes (2)" "more.go"
git -C "$super/libs/edited" add more.go
git -C "$super/libs/edited" commit -qm "add more"
wait_for "Changes (1)"
text G
wait_for "commits · 2 over main" "add more"
keys escape
wait_gone "commits · 2 over main"

step "R switches between the repository and its checked-out submodules without reopening rexdiff"
text R
wait_for "submodules" "super/libs/edited" "changed" "super/libs/clean" "super/libs/moved"
wait_gone "libs/never" "libs/removed"
text moved
wait_line "› moved"
keys enter
resize 150 30
wait_for "super/libs/moved" "no changes"
text G
wait_for "move on"
keys escape
wait_gone "move on"
text R
wait_for "submodules" "super/libs/edited"
text edited
wait_line "› edited"
keys enter
resize 150 30
wait_for "Changes (1)" "lib.go  +1 -1"

step "a comment in a submodule stays after a commit there, and brings the submodule back into the list"
goto 4 "return 2"
comment "stays in the submodule"
git -C "$super/libs/edited" commit -qam "change L"
wait_for "Changes (0)"
text l
wait_for "▶ lib.go:4  stays in the submodule"
wait_gone stale
keys enter
wait_for "Files (" "💬 stays in the submodule"
close_pane
start "$super" -config "$config"
resize 50 30
wait_for "▶ super " "super/libs/edited"

step "the parent has no comments of a submodule, and says what a submodule is"
keys enter
wait_review
# The diff of the parent has the commit of a submodule, not its files.
wait_for "M moved " "D removed " "M top.txt " "R libs/old → renamed " "Changes (6)"
wait_gone lib.go new.txt deep.txt "💬" "●"
open_file "moved " libs/moved
text e
wait_for "libs/moved is a submodule"
text 2
wait_for "Files ("
click_row "▸ libs/"
open_file "  moved" libs/moved
wait_for "submodule"
quit

step "the comments of a submodule come back in it"
git -C "$super/libs/edited" reset -q HEAD~1
start "$super" -config "$config"
resize 50 30
wait_for "▶ super "
pick edited
wait_for "restored 1 unsent comment"
wait_for "💬 stays in the submodule"
text n
wait_cursor "return 2"
text d
wait_gone "💬"
quit

step "above the repositories, rexdiff lists the submodules after the pick, also nested ones"
start "$subs" -config "$config"
resize 50 30
wait_for "repository to review" "▶ lib" "super"
text super
wait_gone lib
keys enter
# The first click moves the cursor, and the second one opens.
click "super/libs/nested"
wait_cursor "super/libs/nested"
click "super/libs/nested"
wait_for "changes in submodules" "▶ nested " "nested/deep"
wait_gone super
keys down enter
wait_review
wait_for "Changes (1)" "deep.txt  +1 -0"
quit

step "in a directory of a submodule, rexdiff opens it at once, and 3 shows its pull request"
# This gh names the repository that it runs in.
mkdir "$work/sub-tools"
cat > "$work/sub-tools/gh" << 'END'
#!/bin/sh
printf '{"number": 8, "title": "PR of %s", "state": "OPEN", "url": "https://github.com/o/lib/pull/8"}' "${PWD##*/}"
END
chmod +x "$work/sub-tools/gh"
start_env "PATH=$work/sub-tools:\$PATH" "$super/libs/edited/pkg" -config "$config"
resize 150 30
wait_for "Changes (1)" "lib.go  +1 -1"
text 3
wait_for "PR of edited #8"
quit

step "with GIT_DIR, rexdiff opens the repository and shows no list"
start_env "GIT_DIR=$super/.git" "$super" -config "$config"
resize 150 30
wait_for "Changes (6)" "M top.txt "
quit

step "a submodule that is gone after the list opened gives an error, and esc closes it"
start "$super" -config "$config"
resize 50 30
wait_for "super/libs/staged"
mv "$super/libs/staged" "$subs/staged"
text staged
wait_line "› staged"
keys enter
wait_for "rexdiff: open" "no such" "esc close"
mv "$subs/staged" "$super/libs/staged"
keys escape
poll "esc does not close the error" stopped

step "rexdiff opens the repository and says why it cannot list the submodules"
real_git=$(command -v git)
mkdir "$work/bad-status"
cat > "$work/bad-status/git" << END
#!/bin/sh
case " \$* " in *" status "*) echo "fatal: status is broken" >&2; exit 128 ;; esac
exec "$real_git" "\$@"
END
chmod +x "$work/bad-status/git"
start_env "PATH=$work/bad-status:\$PATH" "$super" -config "$config"
resize 150 30
wait_for "M top.txt " "status is broken"
quit
