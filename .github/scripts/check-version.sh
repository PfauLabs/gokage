#!/usr/bin/env bash
#
# Refuses a version that cannot be released: check-version.sh <version>
set -euo pipefail

version=${1:?usage: check-version.sh <version>}

fail() {
    echo "::error::$*"
    exit 1
}

module=$(sed -n 's/^module //p' go.mod)
major=${version%%.*}
want=
[ "$major" -lt 2 ] || want=/v$major
have=$(grep -Eo '/v[0-9]+$' <<<"$module" || true)
[ "$have" = "$want" ] ||
    fail "Go does not accept v$version for the module $module: from v2 on the path ends in the major version. Change the module line of go.mod and every import first, see https://go.dev/ref/mod#major-version-suffixes."

# A tag that is gone from GitHub may live on in proxy.golang.org, so none is ever used twice.
tag=$(git ls-remote origin "refs/tags/v$version")
[ -z "$tag" ] || fail "Tag v$version already exists. Pick another version."
if gh release view "v$version" >/dev/null 2>&1; then
    fail "Release v$version already exists, perhaps as a draft."
fi
