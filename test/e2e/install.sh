#!/bin/sh
# Sections 1, 2 and 12: the install, the toggle key and the update.
. "$(dirname "$0")/lib.sh"

# U needs an old and a new release. They build while the first steps run.
for v in 0.1.0 0.2.0; do
	(cd "$root" && go build -buildvcs=false -ldflags "-X main.version=$v" -o "$work/v$v/rexdiff" ./cmd/rexdiff) &
done
mkdir "$work/site"
cat > "$work/serve.go" << 'EOF'
package main

import (
	"net"
	"net/http"
	"os"
)

func main() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(os.Args[1]+"/addr", []byte(l.Addr().String()), 0o600); err != nil {
		panic(err)
	}
	panic(http.Serve(l, http.FileServer(http.Dir(os.Args[1]))))
}
EOF
go build -o "$work/serve" "$work/serve.go" &

# This rex counts the reloads and does not reload the config of the user.
mkdir "$work/rexbin"
cat > "$work/rexbin/rex" << EOF
#!/bin/sh
case \$1 in config) echo "\$*" >> "$work/reloads" ;; *) exec "$REXDIFF_REX" "\$@" ;; esac
EOF
chmod +x "$work/rexbin/rex"

built=$bin
rex_dir=$work/rexhome/.config/rex
installed=$work/bin/rexdiff

# rexdiff_command ARGS... runs the installed rexdiff outside Rex.
rexdiff_command() {
	cp "$built" "$installed"
	out=$(env HOME="$work/rexhome" XDG_CONFIG_HOME= REX_CONFIG= REX_BIN_DIR="$work/rexbin" "$installed" "$@" 2>&1) ||
		fail "rexdiff $* fails: $out"
	wrap "$installed" "$built" PATH="$tools_path" HOME="$work/home" XDG_CONFIG_HOME= REX_CONFIG= \
		REXDIFF_LATEST_URL=http://127.0.0.1:9/none
}

# wrap FILE BINARY NAME=VALUE... makes FILE run BINARY with the variables.
# The toggle starts rexdiff with the login environment, and no user settings
# may get into a test.
wrap() {
	file=$1 target=$2
	shift 2
	rm -f "$file"
	{
		printf '#!/bin/sh\nexec /usr/bin/env EDITOR= VISUAL= GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1'
		printf " '%s'" "$@" "$target"
		printf ' "$@"\n'
	} > "$file"
	chmod +x "$file"
}

# config_has FILTER checks what Rex reads from the installed config.
config_has() {
	screen=$(REX_CONFIG=$rex_dir/init.lua "$REXDIFF_REX" config check --json | jq '{bindings, actions, diagnostics}')
	printf '%s' "$screen" | jq -e "$1" > /dev/null
}

# settings TEXT puts TEXT at the start of the installed settings.
settings() { awk -v s="$1" '{ print } /^local settings = \{/ { print s }' "$work/rexdiff.lua" > "$rex_dir/rexdiff.lua"; }

# toggle ARGS... does what the toggle key does in the block of the agent. If
# it opens rexdiff, $block is the new block.
toggle() {
	out=$(rex do "$rex_dir/init.lua" --action rexdiff_toggle -s "$session" -b "$agent" --json "$@" 2>&1) || return 1
	new=$(printf '%s' "$out" | jq -r '.block_ids[0] // empty')
	[ -z "$new" ] || block=$new
}

toggle_opens() {
	new=
	toggle "$@" || fail "the toggle fails: $out"
	[ -n "$new" ] || fail "the toggle opens nothing: $out"
	poll "the new rexdiff reports no status" reports_app
}

toggle_closes() {
	toggle || fail "the toggle fails: $out"
	[ "$(printf '%s' "$out" | jq -c .closed)" = "[\"$block\"]" ] || fail "the toggle does not close $block: $out"
	poll "the block does not close" block_gone
}

toggle_fails() {
	blocks=$(block_count)
	if toggle; then fail "the toggle works: $out"; fi
	case $out in *"$1"*) ;; *) fail "the error of the toggle is: $out" ;; esac
	[ "$(block_count)" = "$blocks" ] || fail "the toggle opens a block"
}

reports_app() { rex block call -s "$session" -b "$block" program_status | jq -e '.records[0].app == "rexdiff"' > /dev/null; }
block_count() { rex api call -s "$session" session.list_blocks '{}' | jq '.blocks | length'; }
stopped_running() { ! running; }
block_gone() { ! rex api call -s "$session" session.list_blocks '{}' | grep -qF "$block"; }

# placed FILTER checks where the session shows $block. $a is the agent.
placed() {
	screen=$(rex session inspect "$session" --json | jq .windows)
	printf '%s' "$screen" | jq -e --arg a "$agent" --arg b "$block" "$1" > /dev/null || fail "rexdiff is in the wrong place"
}
beside() { placed "[.. | objects | .split? // empty] | any(.direction == \"$1\" and .before.block_id == \$a and .after.block_id == \$b)"; }

step "rexdiff install adds the action and its key to the Rex config"
mkdir -p "$rex_dir" "$work/bin"
echo 'rex.bind("cmd+e", "pane.zoom")' > "$rex_dir/init.lua"
rexdiff_command install
config_has '.bindings == 2 and .actions[0].name == "rexdiff_toggle" and .diagnostics == []' || fail "Rex does not take the config"
file_is "$work/reloads" "config reload" || fail "install does not reload Rex"
cp "$rex_dir/rexdiff.lua" "$work/rexdiff.lua"

step "the toggle opens rexdiff on the right of the agent, and closes it"
toggle_opens
beside horizontal
placed 'any(.focused_block_id == $b)'
resize 150 30
wait_for "Changes (5)" "send → 1 agent"
toggle_closes
placed 'any(.focused_block_id == $a)'

step "comments and typed text come back after the toggle"
toggle_opens
resize 150 30
text "]"
wait_cursor "Some text."
comment "before the toggle"
text jc
text "half a tho"
wait_for "half a tho"
toggle_closes
toggle_opens
resize 150 30
wait_for "💬 before the toggle"
text "]"
wait_cursor "Some text."
text c
wait_for "enter save"
keys up
wait_for "half a tho"
keys escape
wait_gone "half a tho"
text s
wait_for "sent 1 comment to agent"
poll "the agent did not get the comment" file_has "$work/agent.in" "before the toggle"
text q
poll "q does not close the block" block_gone

step "a second press of the toggle key closes rexdiff before it has started"
blocks=$(block_count)
toggle || fail "the toggle fails: $out"
toggle || fail "the toggle fails: $out"
poll "a rexdiff stays" eval '[ "$(block_count)" = "$blocks" ]'

step "the toggle in a second window opens a rexdiff there"
toggle_opens
other=$block
pi=$agent
agent=$(rex run -s "$session" --cwd "$repo" --shell=none --json -- /bin/cat | jq -r '.block_ids[0]')
toggle_opens
toggle_closes
dismiss "$agent"
agent=$pi
block=$other
toggle_closes

step "placement and direction say where the toggle opens rexdiff"
settings 'direction = "down",'
toggle_opens
beside vertical
toggle_closes
settings 'placement = "zoomed",'
toggle_opens
placed 'any(.zoomed_block_id == $b)'
toggle_closes
settings 'placement = "overlay",'
toggle_opens
placed 'any(.[].layers[]; .kind == "floating" and .layout.block_id == $b)'
toggle_closes
toggle_opens placement=tab # the argument wins over the setting
placed 'any(.label == "rexdiff" and .focused_block_id == $b) and length == 2'
toggle_closes

step "the settings of rexdiff.lua reach rexdiff"
settings 'file_list = "left", keybindings = { quit = { "x" } },'
toggle_opens
resize 150 30
wait_for "Changes (5)"
[ "$(column "Changes (5)")" -le 5 ] || fail "the file list is not on the left"
text x
poll "the key of the settings does not quit" block_gone

step "key = false binds no key"
settings 'key = false,'
config_has '.bindings == 1 and (.actions | length) == 1 and .diagnostics == []' || fail "Rex reads something else"

step "the toggle shows a wrong setting and opens nothing"
settings 'layout = "sideways",'
toggle_fails 'config: invalid value for layout: expected one of unified, split, not "sideways"'
settings 'layuot = "split",'
toggle_fails 'config: unknown key "layuot"'
settings 'direction = "left",'
toggle_fails "config: unknown direction left; use right or down"
settings 'placement = "popup",'
toggle_fails "unknown placement popup; use split, zoomed, tab, or overlay"
settings 'editor = print,'
toggle_fails "config: "
settings ''

# toggle_in DIR opens rexdiff from a block that runs in DIR.
toggle_in() {
	pi=$agent
	agent=$(rex split -s "$session" -b "$pi" --cwd "$1" --shell=none --json -- /bin/cat | jq -r '.block_ids[0]')
	toggle_opens
}

leave() {
	rex api call -s "$session" block.close "{\"session_id\": \"$session_id\", \"block_id\": \"$agent\"}" > /dev/null
	agent=$pi
}

step "the toggle closes the list of repositories"
mkdir "$work/ws"
git init -q "$work/ws/app"
git init -q "$work/ws/other"
toggle_in "$work/ws"
resize 50 24
wait_for "repository to review" "▶ app" other
toggle_closes
leave

step "a start moves the settings of rexdiff 0.2.7 to the new files"
sed -e "s|{{BIN}}|$installed|" -e 's|-- placement = "split",|placement = "tab",|' \
	"$root/test/testdata/rexdiff-0.2.7.lua" > "$rex_dir/rexdiff.lua"
rm "$rex_dir/rexdiff_toggle.lua" "$work/reloads"
cp "$built" "$installed"
wrap "$work/start" "$installed" REX_CONFIG="$rex_dir/init.lua" REX_BIN_DIR="$work/rexbin"
bin=$work/start
start "$repo"
resize 150 30
wait_for "Changes (5)"
file_is "$work/reloads" "config reload" || fail "rexdiff does not reload Rex"
config_has '.bindings == 2 and (.actions[0].source | startswith("rexdiff_toggle.lua:"))' || fail "Rex does not take the new files"
quit
wrap "$installed" "$built" PATH="$tools_path" HOME="$work/home" XDG_CONFIG_HOME= REX_CONFIG=
toggle_opens
placed 'any(.label == "rexdiff" and .focused_block_id == $b)'
toggle_closes

step "a start says it if Rex does not reload the new rexdiff_toggle.lua"
echo "-- old" >> "$rex_dir/rexdiff_toggle.lua"
cp "$built" "$installed"
printf '#!/bin/sh\nexit 1\n' > "$work/rexbin/rex"
start "$repo"
resize 150 30
wait_for "Changes (5)" "upgraded rexdiff_toggle.lua. Reload Rex's config yourself: rex config reload"
quit
printf '#!/bin/sh\n' > "$work/rexbin/rex"

step "rexdiff uninstall leaves only the config of the user, however he wrote the line of rexdiff"
sed "s/require(\"rexdiff\")/require 'rexdiff'/" "$rex_dir/init.lua" > "$work/init.lua"
! cmp -s "$work/init.lua" "$rex_dir/init.lua" || fail "init.lua has no require line"
cp "$work/init.lua" "$rex_dir/init.lua"
rexdiff_command uninstall
file_is "$rex_dir/init.lua" 'rex.bind("cmd+e", "pane.zoom")' || fail "init.lua is not as before"
[ "$(ls "$rex_dir")" = init.lua ] || fail "uninstall leaves $(ls "$rex_dir")"

# release puts rexdiff 0.2.0 on the server.
wait
"$work/serve" "$work/site" &
server=$!
at_exit 'kill "$server"'
poll "the server does not start" test -s "$work/site/addr"
url=http://$(cat "$work/site/addr")
archive=rexdiff-v0.2.0-$(go env GOOS)-$(go env GOARCH).tar.gz
tar -czf "$work/site/$archive" -C "$work/v0.2.0" rexdiff
(cd "$work/site" && { shasum -a 256 "$archive" 2> /dev/null || sha256sum "$archive"; }) > "$work/sums"
cat > "$work/site/latest" << EOF
{"tag_name": "v0.2.0", "assets": [
 {"name": "$archive", "browser_download_url": "$url/$archive"},
 {"name": "sha256sums.txt", "browser_download_url": "$url/sha256sums.txt"}]}
EOF

# start_old DIR FLAGS... starts rexdiff 0.1.0, which finds 0.2.0.
start_old() {
	cp "$work/v0.1.0/rexdiff" "$installed"
	wrap "$work/start" "$installed" REXDIFF_LATEST_URL="$url/latest"
	bin=$work/start
	start "$@"
}
drop_comments() {
	text q
	wait_for "1 unsent comment will be lost"
	text Q
	poll "Q does not quit" stopped_running
}
is_new() { [ "$("$installed" -version)" = v0.2.0 ]; }

step "a click on another key does not update, after a failed download rexdiff goes on, and U tries again"
sed 's/^...../00000/' "$work/sums" > "$work/site/sha256sums.txt"
start_old "$repo" -config "$config"
resize 150 30
wait_for "rexdiff v0.2.0 is out: press U or click here to update"
click "f/F next"
text bppf
wait_for "Changes (6)" "│ a.go  +2 -1"
goto 5 "return x"
comment "before the update"
text c
text "closed with esc"
keys escape
wait_for "not saved"
lacks "update failed" || fail "a click on a key starts the update"
text U
wait_for "update failed: $archive does not match its checksum" "💬 before the update"
[ "$("$installed" -version)" = v0.1.0 ] || fail "a bad download replaces rexdiff"
cp "$work/sums" "$work/site/sha256sums.txt"
text U

step "the new rexdiff opens at the same place with the comments and the text that Esc dropped"
# Only the latest version shows the number of comments in place of the release.
wait_for "● 1 unsent comment" "💬 before the update" "vs main" "Changes (6)"
is_new || fail "U does not install the new version"
wait_for "│ a.go  +2 -1"
wait_cursor "return x"
[ "$(column "Changes (6)")" -le 5 ] || fail "the file list is not on the left"
text s
wait_for "sent 1 comment to agent"
poll "the agent did not get the comment" file_has "$work/agent.in" "before the update"
text c
wait_for "enter save"
keys up
wait_for "│ closed with esc"
keys escape
quit

step "a new version waits until the comment box closes"
start_old "$repo" -config "$config"
resize 150 30
wait_for "rexdiff v0.2.0 is out"
text "]"
wait_cursor "Some text."
text Uc
wait_for "rexdiff v0.2.0 is installed. It starts when you are done" "enter save"
text "typed during the update"
keys enter
wait_for "● 1 unsent comment" "💬 typed during the update"
drop_comments

step "a click updates a picked submodule, and the new rexdiff does not ask again"
git -C "$work/ws/other" commit -q --allow-empty -m first
git -C "$work/ws/app" -c protocol.file.allow=always submodule --quiet add "$work/ws/other" lib
git -C "$work/ws/app" commit -qm first
echo picked > "$work/ws/app/lib/picked.txt"
start_old "$work/ws" -config "$config"
resize 50 30
wait_for "repository to review" "▶ app"
keys enter
wait_for "changes in submodules" "app/lib"
keys down enter
wait_review
wait_for "Changes (1)" "picked.txt"
text "]"
wait_cursor picked
comment "in the submodule"
click "click here to update"
wait_for "● 1 unsent comment" "💬 in the submodule" "picked.txt"
is_new || fail "the click does not install the new version"
drop_comments
