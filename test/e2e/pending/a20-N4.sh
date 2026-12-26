#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N4: the settings cannot keep the default key of focus and add one,
# because they do not know the name tab.
step "the settings accept tab, the default key of focus"
got=$("$bin" -check -config '{"keybindings": {"focus": ["tab", "T"]}}' 2>&1) || fail "tab is refused: $got"
