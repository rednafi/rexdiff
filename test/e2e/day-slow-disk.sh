#!/bin/sh
# The repository is on a slow disk, and the user does not wait for it.
. "$(dirname "$0")/lib-day.sh"
change a.go 20 "// a new twenty"
change b.go 20 "// b new twenty"

# While $work/slow exists, each git command waits for a moment.
real_git=$(command -v git)
cat > "$work/tools/git" << END
#!/bin/sh
[ ! -e "$work/slow" ] || sleep 0.5
exec "$real_git" "\$@"
END
chmod +x "$work/tools/git"

# watch GOOD BAD looks at the screen until GOOD passes, and fails if BAD passes
# before that.
watch() {
	end=$(($(date +%s) + wait_seconds))
	until capture && "$1"; do
		! "$2" || fail "the screen passes $2"
		[ "$(date +%s)" -lt "$end" ] || fail "the screen does not pass $1"
	done
}

step "a pane that closes before the first diff keeps the saved comment"
open "$repo"
text "]j"
wait_cursor "// a new twenty"
comment "from before"
close_pane
touch "$work/slow"
start "$repo" -config "$config"
close_pane

step "keys typed before the first diff wait for it, and nothing says that there are no changes"
start "$repo" -config "$config"
text "f]j"
has_changes() { shows "Changes (2)"; }
says_no_changes() { shows "no changes"; }
watch has_changes says_no_changes
resize 150 30
wait_header b.go
wait_cursor "// b new twenty"
text l
wait_for "Comments (1)" "from before"
keys escape

step "after b, the old diff does not show under the name of the new scope"
text b
branch_diff() { shows "vs main" "Changes (3)" "A c.go"; }
old_diff() { shows "vs main" "Changes (2)" && lacks loading; }
watch branch_diff old_diff

step "keys typed right after B go into its list, and the comment box does not wait"
text Bma
wait_for "base branch" "› ma"
keys escape
text u
wait_for "Changes (2)"
text "]jcquick"
wait_for "│ quick" "enter save"
keys enter
wait_for "💬 quick"
rm "$work/slow"
discard
