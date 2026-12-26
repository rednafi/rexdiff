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

# N3: rexdiff keeps only the first line of an error of git. For a repository of
# another user, the lines after it have the command that solves the problem.
step "the error for the repository of another user says what to do"
start_as "$repo" "env GIT_TEST_ASSUME_DIFFERENT_OWNER=1 rexdiff"
resize 50 24
wait_for "dubious ownership" "esc close"
wait_for "safe.directory"
keys escape
poll "esc does not close the error" stopped
