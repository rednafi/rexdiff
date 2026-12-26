#!/bin/sh
# git breaks for a while, in four ways. rexdiff says so, and goes on by itself.
. "$(dirname "$0")/lib-day.sh"

# The repository is inside another one, which must never show.
outer=$repo
new_repo project/inner
change a.go 20 "// a new twenty"

step "the lock of another git does not stop the diff"
open "$repo"
wait_for "Changes (1)"
text "]j"
comment stay
touch "$repo/.git/index.lock"
change b.go 20 "// b with a lock"
wait_for "Changes (2)"
rm "$repo/.git/index.lock"

step "a disk that is read-only gives a note that stays"
chmod -R a-w "$repo/.git/objects"
echo secret > "$repo/unseen.txt"
wait_for "Changes (2)" "some changes do not show"
text jjk
keys ctrl+f escape # a message of a key does not replace the note for good
wait_for "some changes do not show"
chmod -R u+w "$repo/.git/objects"
text r
wait_for "Changes (3)" unseen.txt
wait_gone "do not show"

step "a broken HEAD gives an error, until HEAD is back"
cp "$repo/.git/HEAD" "$work/HEAD"
echo garbage > "$repo/.git/HEAD"
wait_for "refresh failed"
cp "$work/HEAD" "$repo/.git/HEAD"
wait_gone "refresh failed"
wait_for "Changes (3)"

step "without .git, rexdiff keeps the comment and does not show the repository around it"
mv "$repo/.git" "$work/gitdir"
wait_for "refresh failed"
lacks inner/ || fail "the outer repository shows"
text l
wait_for "Comments (1)" stay
keys escape
mv "$work/gitdir" "$repo/.git"
wait_gone "refresh failed"
wait_for "Changes (3)" "💬 stay"
wait_gone stale

step "a repository that the user deletes stays deleted when the pane closes"
delete() { rm -rf "$repo" 2> /dev/null; } # a git of rexdiff can still write there
poll "the repository stays" delete
wait_for "refresh failed"
close_pane
[ ! -e "$repo" ] || fail "the directory is back: $(find "$repo" | head -n 5)"
[ -z "$(git -C "$outer" status --porcelain)" ] || fail "rexdiff changed the outer repository"
