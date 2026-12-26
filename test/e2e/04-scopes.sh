#!/bin/sh
# Section 4: what each scope compares.
. "$(dirname "$0")/lib.sh"

scopes=$work/scopes
mkdir -p "$scopes"
cd "$scopes"
git init -q -b main
for f in both forced gone kept mode moved plain staged undone; do numbered "$f" 1 9 > "$f.txt"; done
echo 'ign*' > .gitignore
mv forced.txt ignored-but-tracked.txt
git add . && git add -f ignored-but-tracked.txt && git commit -qm root
git checkout -qb feat
echo one > one.txt && git add . && git commit -qm "add one"
echo two > two.txt && git add . && git commit -qm "add two"
echo three > three.txt && git add . && git commit -qm "add three"
git checkout -q main
echo upstream > upstream.txt && echo theirs > plain.txt && git add . && git commit -qm "main moves on"
git checkout -q feat
echo "in the index" >> staged.txt && git add staged.txt
echo "in the index" >> both.txt && git add both.txt && echo "in the tree" >> both.txt
echo "in the index" >> undone.txt && git add undone.txt && numbered undone 1 9 > undone.txt
git mv moved.txt renamed.txt
rm gone.txt
git rm -q --cached kept.txt
chmod +x mode.txt
mkdir dir && echo untracked > dir/untracked.txt
echo ignored > ignored.txt
echo more >> ignored-but-tracked.txt
cd "$root"

# lit SCOPE checks that the header dims the names of the other scopes only.
esc=$(printf '\033')
lit() {
	bright=$(rex capture -s "$session" -b "$block" --format=vt | grep -a -m 1 uncommitted |
		sed "s/$esc\[38;5;8m[^$esc]*//g")
	for name in uncommitted branch "last turn" commits; do
		case $bright in
		*"$name"*) [ "$name" = "$1" ] || return 1 ;;
		*) [ "$name" != "$1" ] || return 1 ;;
		esac
	done
}

step "u lists what differs from HEAD, staged or not"
start "$scopes" -config "$config"
resize 150 30
wait_for "Changes (7)"
wait_line "A dir/untracked.txt" "+1 -0"
wait_line "M both.txt" "+2 -0"
wait_line "D gone.txt" "+0 -9"
wait_line "M ignored-but-tracked.txt" "+1 -0"
wait_line "M mode.txt" "+0 -0"
wait_line "R moved.txt → renamed.txt" "+0 -0"
wait_line "M staged.txt" "+1 -0"
# The tree has the committed text of undone.txt and kept.txt.
wait_gone " ignored.txt" undone.txt kept.txt " one.txt"
until_screen lit uncommitted
text f
wait_header both.txt
wait_for "10 ▎ in the index" "11 ▎ in the tree"

step "the key of the scope that shows says so, and the cursor stays"
goto 10 "in the index"
text u
wait_for "already showing uncommitted"
wait_cursor "in the index"

step "b adds the commits of the branch, but not the new ones of its base"
text b
wait_for "Changes (10)" "vs main ▾" "A one.txt" "A two.txt" "A three.txt" "D gone.txt" "A dir/untracked.txt"
wait_gone upstream.txt
until_screen lit branch

step "the file stays when the scope changes, if the scope has it"
click "R moved.txt → renamed.txt"
wait_header "moved.txt → renamed.txt"
text u
wait_for "Changes (7)"
wait_header "moved.txt → renamed.txt"
text b
wait_for "Changes (10)"
text f
wait_header staged.txt
text f
wait_header three.txt
text u
wait_for "Changes (7)"
wait_header dir/untracked.txt

step "the scope stays when the tab changes, and b leaves the Files tab"
text b
wait_for "Changes (10)"
text 2
wait_for "Files ("
wait_gone uncommitted "vs main"
text 1
wait_for "Changes (10)" "vs main"
text 2
wait_for "Files ("
text u
wait_for "Changes (7)"
text 3
wait_for "no git remote"
text btg
wait_for "press 1 for the changes" "no git remote"
text 1
wait_for "Changes (7)"
until_screen lit uncommitted

step "the last of many scope keys wins"
text ubtbutub
wait_for "vs main" "Changes (10)"
text u
wait_for "Changes (7)"

step "a commit empties u, and b keeps its files"
echo ours > "$scopes/plain.txt"
wait_for "Changes (8)"
git -C "$scopes" add -A
git -C "$scopes" commit -qm "commit all"
wait_for "no changes" "Changes (0)"
text b
wait_for "Changes (11)" "M plain.txt"

step "a merge conflict shows its markers"
text u
wait_for "no changes"
if git -C "$scopes" merge -q main > /dev/null 2>&1; then fail "the merge has no conflict"; fi
wait_for "Changes (2)" "M plain.txt" "A upstream.txt" "▎ <<<<<<< HEAD" "ours" "▎ =======" "▎ theirs" "▎ >>>>>>> main"

step "after a merge of the base, b leaves out the changes of the base"
echo "ours and theirs" > "$scopes/plain.txt"
git -C "$scopes" add -A
git -C "$scopes" commit -qm "merge main"
wait_for "no changes"
text b
wait_for "Changes (11)" "vs main" "M plain.txt"
wait_gone upstream.txt

step "g on an empty commit says that there are no changes"
git -C "$scopes" commit -q --allow-empty -m "an empty one"
text G
wait_for "an empty one"
text k
wait_line "▶" "an empty one"
keys enter
wait_for "no changes" "Changes (0)"

step "g opens the list if the picked commit is no longer on the branch"
text u
git -C "$scopes" commit -q --allow-empty --amend -m "amended by the agent"
text g
wait_for "commits · " "amended by the agent"
keys escape
wait_gone "amended by the agent"

step "b says that the base is gone, and B picks another"
text u
wait_for "Changes (0)"
until_screen lit uncommitted
git -C "$scopes" branch -qD main
text b
wait_for "no merge base with main" "Changes (0)"
text B
wait_line "▶" feat
keys enter
wait_for "vs feat ▾" "no changes"
quit

step "without a commit, u shows all the files, and b and g say why they show none"
empty=$work/empty
mkdir "$empty"
git -C "$empty" init -q -b main
echo a > "$empty/a.txt"
echo b > "$empty/b.txt"
git -C "$empty" add b.txt
start "$empty" -config "$config"
resize 150 30
wait_for "Changes (2)" "A a.txt" "A b.txt"
text b
wait_for "no commits yet" "Changes (0)"
text u
wait_for "Changes (2)"
text g
wait_for "commits · last 50" "no commits yet" "esc cancel"
keys enter
keys escape
wait_gone "no commits yet"
wait_for "Changes (2)"

step "g shows the first commit of a repository"
git -C "$empty" add -A
git -C "$empty" commit -qm "the root"
wait_for "no changes"
text g
wait_line "▶" "the root"
keys enter
wait_for "Changes (2)" "A a.txt" "A b.txt"
quit

step "in a clone, b shows the commits that are not on origin"
git clone -q "$empty" "$work/clone"
echo c > "$work/clone/c.txt"
git -C "$work/clone" add -A
git -C "$work/clone" commit -qm "not pushed"
start "$work/clone" -config "$config"
resize 150 30
wait_for "no changes"
text b
wait_for "vs origin/main ▾" "Changes (1)" "A c.txt"
quit

step "too many changed files show as a number, and the other scopes work"
many=$work/many
git init -q -b main "$many"
git -C "$many" commit -q --allow-empty -m root
file=$(echo x | git -C "$many" hash-object -w --stdin)
awk -v id="$file" 'BEGIN { for (i = 1; i <= 20001; i++) printf "100644 %s\tf%05d\n", id, i }' |
	git -C "$many" update-index --index-info
tree=$(git -C "$many" write-tree)
rm "$many/.git/index"
git -C "$many" update-ref refs/heads/feat "$(git -C "$many" commit-tree -p main -m "a lot" "$tree")"
# No file is in the working tree. So u sees all of them deleted.
git -C "$many" symbolic-ref HEAD refs/heads/feat
start "$many" -config "$config"
resize 150 30
wait_for "20001 files changed — too many to show" "Changes (20001)"
text b
wait_for "no changes" "Changes (0)"
text g
wait_line "▶" "a lot"
keys enter
wait_for "20001 files changed — too many to show" "Changes (20001)"
text u
until_screen lit uncommitted
wait_for "Changes (20001)"
quit
