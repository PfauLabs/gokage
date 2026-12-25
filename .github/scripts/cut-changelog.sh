#!/usr/bin/env bash
#
# Turns the [Unreleased] section of a Keep a Changelog file into a released version.
#
#   cut-changelog.sh 0.1.0 2026-12-25 [CHANGELOG.md]
#
# A file that already has the section is left alone, so a failed release can be run again.
set -euo pipefail

version=${1:?usage: cut-changelog.sh <version> <date> [file]}
date=${2:?usage: cut-changelog.sh <version> <date> [file]}
file=${3:-CHANGELOG.md}
repo=https://github.com/${GITHUB_REPOSITORY:-PfauLabs/gokage}

fail() {
    echo "$*" >&2
    exit 1
}

# Stricter than semver on purpose: Go refuses leading zeros and build metadata in a tag.
number='(0|[1-9][0-9]*)'
[[ $version =~ ^$number\.$number\.$number(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?$ ]] ||
    fail "'$version' is not a version; expected MAJOR.MINOR.PATCH without a leading v."

if grep -Fq "## [$version]" "$file"; then
    echo "$file already has a [$version] section; leaving it alone."
    exit 0
fi
awk '/^## / { inside = /^## \[Unreleased\]/ } inside && /^[-*] / { found = 1 } END { exit !found }' "$file" ||
    fail "Nothing is recorded under [Unreleased] in $file; a release needs an entry."

# The previous version comes from the compare link, not from the tags, so it cannot
# disagree with what the file says. The first release has no link yet.
previous=$(sed -n 's/^\[unreleased\]: .*\/compare\/v\(.*\)\.\.\.HEAD$/\1/p' "$file")
[ -n "$previous" ] || printf '\n[unreleased]:\n' >>"$file"

cut=$(awk -v version="$version" -v date="$date" -v repo="$repo" -v previous="$previous" '
    /^\[unreleased\]:/ {
        print "[unreleased]: " repo "/compare/v" version "...HEAD"
        print "[" version "]: " repo (previous ? "/compare/v" previous "...v" : "/releases/tag/v") version
        next
    }
    { print }
    /^## \[Unreleased\]/ { print "\n## [" version "] - " date }
' "$file")
printf '%s\n' "$cut" >"$file"
echo "Cut $version ($date) in $file."
