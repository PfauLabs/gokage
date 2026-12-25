#!/usr/bin/env bash
#
# Prints the release notes of a version: its section of the changelog and its link.
#
#   release-notes.sh 0.1.0 [CHANGELOG.md]
set -euo pipefail

version=${1:?usage: release-notes.sh <version> [file]}
file=${2:-CHANGELOG.md}

# index() instead of a pattern, because the version contains dots.
body=$(awk -v heading="## [$version]" -v link="[$version]: " '
    index($0, link) == 1 { url = substr($0, length(link) + 1) }
    /^## / || /^\[.*\]: / { inside = index($0, heading) == 1; next }
    inside && (/[^[:space:]]/ || started) { print; started = 1 }
    END { if (started && url) print "\n**Full changelog**: " url }
' "$file" | cat -s)
[ -n "$body" ] || {
    echo "No '## [$version]' section in $file, or it is empty." >&2
    exit 1
}
printf '%s\n' "$body"
