#!/usr/bin/env bash
#
# Runs install.sh against a local stand-in for GitHub Releases:
#
#   test-install.sh gokage-<version>-<os>-<arch>.tar.gz    (an archive for this machine)
#
# INSTALL_SH_SHELL names the shell that runs install.sh; dash finds bashisms.
#
# shellcheck disable=SC2329 # `expect` calls functions by name.
set -euo pipefail

archive=${1:?usage: test-install.sh <archive>}
shell=$(command -v "${INSTALL_SH_SHELL:-sh}")
root=$(cd "$(dirname "$0")/../.." && pwd)
name=$(basename "$archive" .tar.gz)
version=${name#gokage-}
version=${version%-*-*}

work=$(mktemp -d)
server=
trap '[ -z "$server" ] || kill "$server"; rm -rf "$work"' EXIT
mkdir "$work/home"

publish() { # publish <version>: an archive with a good checksum, under that version
    local dir="$work/releases/download/v$1"
    mkdir -p "$dir"
    cp "$archive" "$dir/${name/$version/$1}.tar.gz"
    (cd "$dir" && sha256sum ./*.tar.gz | sed 's# \./# #' >SHA256SUMS.txt)
}
publish "$version"
publish 9.9.8
sed -i.bak 's/^......../00000000/' "$work/releases/download/v9.9.8/SHA256SUMS.txt"
publish 9.9.7
: >"$work/releases/download/v9.9.7/SHA256SUMS.txt"

python3 -I "$root/.github/scripts/fake-release-server.py" "$work/releases" "v$version" "$work/port" 2>"$work/server.log" &
server=$!
for _ in $(seq 300); do
    [ ! -s "$work/port" ] || break
    sleep 0.1
done
url=http://127.0.0.1:$(cat "$work/port")

failed=0
expect() { # expect <what> <condition>...
    local what=$1
    shift
    if "$@"; then
        echo "ok   - $what"
    else
        echo "FAIL - $what" >&2
        cat "$work/out" >&2
        failed=1
    fi
}
install() { # install <bin dir> [VAR=value]...: sets $status, writes $work/out
    local bin=$1
    shift
    status=0
    env HOME="$work/home" GOKAGE_BIN_DIR="$bin" GOKAGE_RELEASES_URL="$url" "$@" \
        "$shell" "$root/install.sh" >"$work/out" 2>&1 || status=$?
}
installed() { [ "$status" -eq 0 ] && [ "$("$1/gokage" --version)" = "gokage $version" ]; }
# A refusal says why and leaves nothing behind.
refused() { # refused <bin dir> <words of the message>
    [ "$status" -ne 0 ] && grep -q "$2" "$work/out" && [ -z "$(find "$1" -name '.gokage.*' 2>/dev/null)" ]
}
path_without() { # a directory with what install.sh runs, but for the commands named
    local dir tool path
    dir=$(mktemp -d "$work/path.XXXXXX")
    for tool in uname sysctl curl wget sed tr tail awk grep sha256sum shasum perl mktemp rm mkdir tar gzip cp chmod mv go; do
        case " $* " in *" $tool "*) continue ;; esac
        if path=$(command -v "$tool"); then ln -s "$path" "$dir/$tool"; fi
    done
    echo "$dir"
}

bin=$work/new/bin
install "$bin"
expect "installs the latest release" installed "$bin"
expect "says how to extend PATH" grep -q "export PATH=" "$work/out"

install "$bin" GOKAGE_VERSION="v$version"
expect "replaces an earlier gokage" installed "$bin"

install "$work/default" GOKAGE_BIN_DIR= GOKAGE_VERSION="$version"
expect "installs into ~/.local/bin" installed "$work/home/.local/bin"

install "$bin" PATH="$(path_without go)"
expect "installs without Go" installed "$bin"
expect "warns that Go is missing" grep -q "needs the go command" "$work/out"

mkdir "$work/foreign" "$work/directory" "$work/directory/gokage"
echo mine >"$work/foreign/gokage"
install "$work/foreign"
expect "refuses to replace a foreign file" refused "$work/foreign" "is not a gokage binary"
expect "leaves the foreign file alone" grep -qx mine "$work/foreign/gokage"
install "$work/directory"
expect "refuses to replace a directory" refused "$work/directory" "is not a gokage binary"

install "$bin" GOKAGE_VERSION=9.9.8
expect "refuses a wrong checksum" refused "$bin" "checksum of .* is wrong"
install "$bin" GOKAGE_VERSION=9.9.7
expect "refuses a missing checksum" refused "$bin" "checksum of .* is wrong"
install "$bin" GOKAGE_VERSION=0.0.1
expect "names the file it cannot download" refused "$bin" "cannot download .*0.0.1"
install "$bin" GOKAGE_RELEASES_URL="$url/none"
expect "says that it cannot tell the latest release" refused "$bin" "set GOKAGE_VERSION"
status=0
expect "keeps the installed binary after each refusal" installed "$bin"

install "$work/none" PATH="$(path_without curl wget)"
expect "asks for curl or wget" refused "$work/none" "curl or wget is needed"
if command -v wget >/dev/null; then
    install "$work/wget" PATH="$(path_without curl)"
    expect "installs the latest release with wget" installed "$work/wget"
else
    echo "skip - there is no wget here"
fi
exit "$failed"
