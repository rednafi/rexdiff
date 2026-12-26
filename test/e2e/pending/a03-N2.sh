#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# start_as DIR COMMAND starts rexdiff with a shell command, such as
# 'rexdiff -wrap off sub', in DIR. start always gives the repository as the
# last argument, and an absolute one.
start_as() {
	printf '#!/bin/sh\nPATH=%s:$PATH\nexec %s\n' "$(dirname "$bin")" "$2" > "$work/command"
	chmod +x "$work/command"
	real_bin=$bin bin=$work/command
	start "$1"
	bin=$real_bin
}

# N2: in Rex, only an error about the repository waits for a key. With a log
# file that cannot open, rexdiff stops at once and its pane closes.
step "an error about the log stays on the screen in Rex"
start_as "$repo" "env REXDIFF_LOG=$work/nowhere/log rexdiff"
resize 50 14
wait_for "open log" "esc close"
keys escape
poll "esc does not close the error" stopped
