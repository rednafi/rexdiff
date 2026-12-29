#!/bin/sh
# One agent works in a repository, and a second one in a submodule of it.
. "$(dirname "$0")/lib-day.sh"

lib=$repo
new_repo parent
parent=$repo core=$repo/libs/core
in_repo git -c protocol.file.allow=always submodule add "$lib" libs/core
commit "add the submodule"
hire parent-agent "$parent"
hire core-agent "$core"
repo=$core
change a.go 20 "// a changed in core"
repo=$parent
change b.go 10 "// b changed in the parent"

step "rexdiff asks which repository, and says later which one shows"
start "$parent" -agent parent-agent -config "$config"
resize 59 30
wait_for "changes in submodules" "parent/libs/core"
text core
wait_cursor libs/core
keys enter
wait_review
wait_for "Changes (1)" "// a changed in core" "send → 3 agents"
wait_line "libs/core" "1 Changes"

step "a comment stays on its line after a commit in the submodule"
text "]j"
wait_cursor "// a changed in core"
comment "from the core"
git -C "$core" commit -qam "commit in core"
wait_for "no changes"
text b
wait_for "Changes (1)" "💬 from the core"
wait_gone stale

step "s asks for the agent, and each one gets the path from its own directory"
text s
wait_for "send to which agent?"
wait_cursor parent-agent
click core-agent
wait_cursor core-agent
keys enter
wait_for "sent 1 comment to core-agent"
got core-agent "a.go:20" "from the core"
! file_has "$work/core-agent.in" "libs/core/a.go" || fail "the path starts at the parent"
comment "for the parent"
text s
wait_cursor core-agent
click parent-agent
wait_cursor parent-agent
keys enter
wait_for "sent 1 comment to parent-agent"
got parent-agent "libs/core/a.go:20" "for the parent"
quit

step "the parent shows its own change, and the new commit of the submodule"
open "$parent"
wait_for "Changes (2)" "M b.go" "libs/core"
quit
