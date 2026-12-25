#!/usr/bin/env bash
#
# Runs the gokage of an archive with an empty home and nothing on PATH but Go:
#
#   smoke-test.sh gokage-<version>-<os>-<arch>.tar.gz    (.zip on Windows, from Git Bash)
set -euo pipefail

archive=${1:?usage: smoke-test.sh <archive>}
name=$(basename "$archive")
name=${name%.zip}
name=${name%.tar.gz}
version=${name#gokage-}
version=${version%-*-*}

fail() {
    echo "FAIL: $*" >&2
    exit 1
}

work=$(mktemp -d)
# Go makes the files of its module cache read-only.
trap 'chmod -R u+w "$work"; rm -rf "$work"' EXIT
mkdir "$work/home" "$work/module"
case "$archive" in
    *.zip) 7z x -bd -o"$work" "$archive" >/dev/null ;;
    *) tar -xzf "$archive" -C "$work" ;;
esac
gokage=$work/$name/gokage
home=$work/home
[ "${OS:-}" != Windows_NT ] || home=$(cygpath -w "$home")

run() { # run <PATH> <argument>...
    local path=$1
    shift
    # Windows needs the last five: Go finds its cache and the system libraries through them.
    env -i PATH="$path" HOME="$home" USERPROFILE="$home" LOCALAPPDATA="$home" \
        SYSTEMROOT="${SYSTEMROOT:-}" TEMP="${TEMP:-}" TMP="${TMP:-}" "$gokage" "$@"
}

actual=$(run /nowhere --version | tr -d '\r')
[ "$actual" = "gokage $version" ] || fail "--version printed '$actual' instead of 'gokage $version'"

cd "$work/module"
printf 'module example.com/clean\n\ngo 1.26.0\n' >go.mod
printf 'package main\n\nfunc main() { println("clean") }\n' >main.go
run "$(dirname "$(command -v go)"):/usr/bin:/bin" check . --profile all || fail "check exited with $? on a clean module"

status=0
output=$(run /nowhere check . --profile all 2>&1) || status=$?
[ "$status" -eq 2 ] || fail "check without Go exited with $status instead of 2: $output"
grep -qw go <<<"$output" || fail "the error without Go does not name it: $output"
echo "$name works."
