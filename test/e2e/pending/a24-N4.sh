#!/bin/sh
. "$(dirname "$0")/../lib.sh"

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

reports_app() { rex block call -s "$session" -b "$block" program_status | jq -e '.records[0].app == "rexdiff"' > /dev/null; }
block_gone() { ! rex api call -s "$session" session.list_blocks '{}' | grep -qF "$block"; }

# placed FILTER checks where the session shows $block. $a is the agent.
placed() {
	screen=$(rex session inspect "$session" --json | jq .windows)
	printf '%s' "$screen" | jq -e --arg a "$agent" --arg b "$block" "$1" > /dev/null || fail "rexdiff is in the wrong place"
}
beside() { placed "[.. | objects | .split? // empty] | any(.direction == \"$1\" and .before.block_id == \$a and .after.block_id == \$b)"; }

mkdir -p "$rex_dir" "$work/bin"
rexdiff_command install
cp "$rex_dir/rexdiff.lua" "$work/rexdiff.lua"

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

cp "$work/sums" "$work/site/sha256sums.txt"

# N4: reviewers() lists the blocks of all windows. So the key closes the
# rexdiff of an agent in another window, and nothing shows here.
step "the toggle beside an agent in a second window opens rexdiff there"
toggle_opens
first=$block
pi=$agent
agent=$(rex run -s "$session" --cwd "$repo" --shell=none --json -- /bin/cat | jq -r '.block_ids[0]')
toggle_opens
block=$first
block_gone && fail "the toggle closes the rexdiff of the other window"
