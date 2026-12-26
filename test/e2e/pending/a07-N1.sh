#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N1: with a new version out, a click anywhere on the bottom line, or in the
# list of all the keys, starts the update. Only the text "click here to
# update" may do that.
step "a click on a key hint does not start the update"
mkdir -p "$work/old"
cat > "$work/old/serve.go" << 'GO'
// serve is a release server whose latest release has no files. So an
// update starts and fails, and changes nothing.
package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
)

func main() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(os.Args[1], []byte(l.Addr().String()), 0o600); err != nil {
		panic(err)
	}
	panic(http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, `{"tag_name": "v9.9.9", "assets": []}`)
	})))
}
GO
(cd "$root" && go build -buildvcs=false -ldflags "-X main.version=0.0.1" -o "$work/old/rexdiff" ./cmd/rexdiff &&
	go build -o "$work/old/serve" "$work/old/serve.go") || fail "go build failed"
"$work/old/serve" "$work/old/addr" &
server=$!
at_exit "kill $server"
poll "the release server does not start" test -s "$work/old/addr"
# start sets REXDIFF_LATEST_URL, so set it again after that.
cat > "$work/old/start" << EOF2
#!/bin/sh
REXDIFF_LATEST_URL=http://$(cat "$work/old/addr") exec "$work/old/rexdiff" "\$@"
EOF2
chmod +x "$work/old/start"
bin=$work/old/start
start "$repo" -config "$config"
resize 150 30
wait_for "click here to update"
click "f/F next"
goto 3 "**new**"
lacks "update failed" || fail "a click on a key hint starts the update"
