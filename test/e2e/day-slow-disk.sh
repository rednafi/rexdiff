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

# never BAD GOOD watches the screen until GOOD, and fails on a screen with BAD.
never() {
	bad=$1
	shift
	capture
	until shows "$@"; do
		lacks "$bad" || fail "the screen says: $bad"
		[ "$(date +%s)" -lt $((never_from + wait_seconds)) ] || fail "the screen does not show: $*"
		capture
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
never_from=$(date +%s)
never "no changes" "Changes (2)"
resize 150 30
wait_header b.go
wait_cursor "// b new twenty"
text l
wait_for "Comments (1)" "from before"
keys escape

step "after b, the old diff does not show under the name of the new scope"
text b
old_diff() { shows "vs main" "Changes (2)" && lacks loading; }
end=$(($(date +%s) + wait_seconds))
until capture && shows "vs main" "Changes (3)" "A c.go"; do
	! old_diff || fail "the header says vs main, over the uncommitted changes"
	[ "$(date +%s)" -lt "$end" ] || fail "the changes of the branch do not show"
done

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
