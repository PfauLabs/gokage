#!/usr/bin/env bash
#
# The GitHub Action (action.yml): builds the gokage that was checked out for the action and
# runs it.
set -euo pipefail

fail() {
    echo "::error::$*"
    exit 2
}

case "$INPUT_FAIL_ON_FINDINGS" in
    true | false) ;;
    *) fail "fail-on-findings must be true or false, got '$INPUT_FAIL_ON_FINDINGS'." ;;
esac
[ -d "$INPUT_PATH" ] || fail "There is no directory '$INPUT_PATH'. Does actions/checkout run before gokage?"
command -v go >/dev/null || fail "gokage needs the go command. Add actions/setup-go before this step."

# gokage has to be built with the Go of the project or a newer one, or it cannot read the
# packages which that Go compiles. The settings of the project must not reach the build.
linter=$RUNNER_TEMP/gokage/gokage$(go env GOEXE)
toolchain=$(cd "$INPUT_PATH" && go env GOVERSION)
(
    cd "$GITHUB_ACTION_PATH"
    GOTOOLCHAIN=$toolchain+auto GOFLAGS='' GOWORK=off CGO_ENABLED=0 GOOS='' GOARCH='' \
        go build -trimpath -buildvcs=false -ldflags "-X main.version=${ACTION_REF#v}" -o "$linter" .
) || fail "gokage could not be built with $toolchain."

flags=(--color never)
[ -z "$INPUT_PROFILE" ] || flags+=(--profile "$INPUT_PROFILE")
[ -z "$INPUT_ONLY" ] || flags+=(--only "$INPUT_ONLY")
[ -z "$INPUT_IGNORE" ] || flags+=(--ignore "$INPUT_IGNORE")
[ -z "$INPUT_BASELINE" ] || flags+=(--baseline "$INPUT_BASELINE")
[ -z "$INPUT_SINCE" ] || flags+=(--since "$INPUT_SINCE")
check() {
    "$linter" check "$INPUT_PATH" "${flags[@]}" "$@"
}

# gokage reports paths relative to the project, GitHub wants them relative to the repository.
prefix=${INPUT_PATH#./}
prefix=${prefix%/}/
[ "$prefix" != ./ ] || prefix=

if [ -n "$INPUT_SARIF" ]; then
    mkdir -p "$(dirname "$INPUT_SARIF")"
    status=0
    report=$(check --format sarif) || status=$?
    [ "$status" -le 1 ] || exit "$status"
    PREFIX=${prefix// /%20} awk '
        /^ *"uri": "/ && !/"uri": "file:/ { i = index($0, ": \""); $0 = substr($0, 1, i + 2) ENVIRON["PREFIX"] substr($0, i + 3) }
        { print }
    ' <<<"$report" >"$INPUT_SARIF"
fi

status=0
report=$(check) || status=$?
printf '%s\n' "$report"
PREFIX=$prefix awk '
    function escape(text) { gsub(/%/, "%25", text); gsub(/\r/, "", text); return text }
    function property(text) { text = escape(text); gsub(/:/, "%3A", text); gsub(/,/, "%2C", text); return text }
    /^(error|warning)\[[a-z-]+\]: / {
        level = $0; sub(/\[.*/, "", level)
        rule = $0; sub(/^[a-z]+\[/, "", rule); sub(/\].*/, "", rule)
        message = $0; sub(/^[^ ]+ /, "", message)
        next
    }
    level && /^ *--> / {
        at = $0; sub(/^ *--> /, "", at)
        n = split(at, parts, ":")
        file = substr(at, 1, length(at) - length(parts[n - 1]) - length(parts[n]) - 2)
        printf "::%s file=%s,line=%s,col=%s,title=gokage %s::%s\n", level, property(ENVIRON["PREFIX"] file),
            parts[n - 1], parts[n] + 0, rule, escape(message)
        level = ""
    }
' <<<"$report"

[ "$status" -ne 1 ] || [ "$INPUT_FAIL_ON_FINDINGS" = true ] || status=0
exit "$status"
