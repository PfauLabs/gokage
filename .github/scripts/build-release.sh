#!/usr/bin/env bash
#
# Builds, packs and checks the archives of every platform, from the module in the current
# directory: build-release.sh <version> <output directory>
set -euo pipefail

version=${1:?usage: build-release.sh <version> <output directory>}
out=${2:?usage: build-release.sh <version> <output directory>}
scripts=$(cd "$(dirname "$0")" && pwd)

mkdir -p "$out"
out=$(cd "$out" && pwd)
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

for platform in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
    os=${platform%/*}
    arch=${platform#*/}
    name=gokage-$version-$os-$arch
    exe=gokage
    [ "$os" != windows ] || exe=gokage.exe

    echo "$name"
    mkdir "$stage/$name"
    # The release commit does not exist yet: -buildvcs would record its parent as modified.
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false \
        -ldflags "-s -w -X main.version=$version" -o "$stage/$name/$exe" .
    cp LICENSE "$stage/$name/"
    if [ "$os" = windows ]; then
        (cd "$stage" && zip -qr "$out/$name.zip" "$name")
    else
        tar -C "$stage" -czf "$out/$name.tar.gz" "$name"
    fi
done

(cd "$out" && sha256sum "gokage-$version"-* >SHA256SUMS.txt)
python3 -I "$scripts/check-archives.py" "$out" "$HOME" "$PWD" "$(go env GOROOT)" "$(go env GOMODCACHE)"
