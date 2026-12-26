#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N3: a width of 40.5 gives "expected a whole number, not a number".
step "the message for a width that is not whole says what is wrong"
got=$("$bin" -check -config '{"file_list_width": 40.5}' 2>&1) && fail "40.5 is accepted"
case $got in *"not a number"*) fail "the message is: $got" ;; esac
