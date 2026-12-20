#!/bin/sh
# Print each target of a Makefile with the comment block above it.
awk '/^#/{c=c substr($0,3)" "; next}
/^[a-zA-Z0-9_\/.-]+:/{split($0,t,":"); if (t[1] !~ /^(tools|help)/) printf "%-28s %s\n", t[1], c}
{c=""}' "${1:-Makefile}"
