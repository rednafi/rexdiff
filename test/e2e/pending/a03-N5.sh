#!/bin/sh
. "$(dirname "$0")/../lib.sh"

# N5: if git cannot list the files, the Files tab says "no files". The error
# shows only for some seconds at the bottom.
step "the Files tab shows the error of git, not \"no files\""
bad_index=$work/bad_index
cp -R "$repo" "$bad_index"
echo junk > "$bad_index/.git/index"
start "$bad_index"
resize 150 30
text 2
wait_for "Files (0)"
wait_line "git ls-files" "│" # beside the list, not in the bottom line
quit
