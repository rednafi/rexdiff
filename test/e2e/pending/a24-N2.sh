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

# config_has FILTER checks what Rex reads from the installed config.
config_has() {
	screen=$(REX_CONFIG=$rex_dir/init.lua "$REXDIFF_REX" config check --json | jq '{bindings, actions, diagnostics}')
	printf '%s' "$screen" | jq -e "$1" > /dev/null
}

# settings TEXT puts TEXT at the start of the installed settings.
settings() { awk -v s="$1" '{ print } /^local settings = \{/ { print s }' "$work/rexdiff.lua" > "$rex_dir/rexdiff.lua"; }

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

# N2: isRequireLine knows only require("rexdiff"). Other quotes stay in
# init.lua, and the rest of the config after the line is lost.
step "rexdiff uninstall removes a require with other quotes"
printf '%s\n' "require 'rexdiff'" 'rex.bind("cmd+e", "pane.zoom")' > "$rex_dir/init.lua"
rexdiff_command uninstall
config_has '.bindings == 1 and .diagnostics == []' || fail "after the uninstall, Rex does not load init.lua"
printf 'rex.bind("cmd+e", "pane.zoom")\nrequire("rexdiff")\n' > "$rex_dir/init.lua"
rexdiff_command install
