#!/bin/sh
# Installs gokage (https://github.com/PfauLabs/gokage) on Linux and macOS.
#
#   curl -fsSL https://github.com/PfauLabs/gokage/releases/latest/download/install.sh | sh
#
# Environment:
#   GOKAGE_VERSION       release to install, such as 0.1.0 (default: the latest)
#   GOKAGE_BIN_DIR       where the binary goes (default: ~/.local/bin)
#   GOKAGE_RELEASES_URL  where the releases are, for a mirror or a test
set -eu

releases=${GOKAGE_RELEASES_URL:-https://github.com/PfauLabs/gokage/releases}
bin_dir=${GOKAGE_BIN_DIR:-$HOME/.local/bin}

die() {
    echo "gokage: $*" >&2
    exit 1
}

has() { command -v "$1" >/dev/null 2>&1; }

detect_platform() {
    os=$(uname -s)
    arch=$(uname -m)
    case "$os" in
        Linux) os=linux ;;
        Darwin)
            os=darwin
            # A shell under Rosetta reports x86_64 on Apple Silicon.
            [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || echo 0)" = 0 ] || arch=arm64
            ;;
        MINGW* | MSYS* | CYGWIN*) die "on Windows, use install.ps1" ;;
        *) die "there is no build for $os; try 'go install github.com/PfauLabs/gokage@latest'" ;;
    esac
    case "$arch" in
        x86_64 | amd64) arch=amd64 ;;
        aarch64 | arm64) arch=arm64 ;;
        *) die "there is no build for $arch; try 'go install github.com/PfauLabs/gokage@latest'" ;;
    esac
    echo "$os-$arch"
}

download() { # download <url> <file>
    if has curl; then curl -fsSL --retry 3 "$1" -o "$2"; else wget -q "$1" -O "$2"; fi
}

# The page of the latest release redirects to its tag. The API would say the same, but its
# limit of 60 requests an hour is often used up on shared CI runners.
latest_version() {
    if has curl; then
        location=$(curl -fsSL -o /dev/null -w '%{url_effective}' "$releases/latest") || location=
    else
        location=$(wget -S -O /dev/null "$releases/latest" 2>&1 | sed -n 's/^ *[Ll]ocation: *\([^ ]*\).*/\1/p' | tr -d '\r' | tail -n 1)
    fi
    case "$location" in
        */tag/v*) echo "${location##*/tag/v}" ;;
        *) die "cannot tell the latest release from $releases/latest; set GOKAGE_VERSION" ;;
    esac
}

sha256() {
    if has sha256sum; then
        sha256sum "$1"
    elif has shasum; then
        shasum -a 256 "$1"
    else
        die "sha256sum or shasum is needed to check the download"
    fi
}

main() {
    has curl || has wget || die "curl or wget is needed"
    platform=$(detect_platform)
    version=${GOKAGE_VERSION:-$(latest_version)}
    version=${version#v}
    name=gokage-$version-$platform
    url=$releases/download/v$version
    dest=$bin_dir/gokage

    # Every gokage binary names its module, so any other file of that name is somebody else's.
    if [ -e "$dest" ] || [ -L "$dest" ]; then
        { [ -f "$dest" ] && grep -q github.com/PfauLabs/gokage "$dest"; } ||
            die "$dest is not a gokage binary, so it stays; set GOKAGE_BIN_DIR to another directory"
    fi

    tmp=$(mktemp -d)
    new=
    trap 'rm -rf "$tmp" ${new:+"$new"}' EXIT

    echo "Installing gokage $version ($platform)"
    download "$url/$name.tar.gz" "$tmp/$name.tar.gz" || die "cannot download $url/$name.tar.gz"
    download "$url/SHA256SUMS.txt" "$tmp/SHA256SUMS.txt" || die "cannot download $url/SHA256SUMS.txt"
    want=$(awk -v file="$name.tar.gz" '$2 == file { print $1 }' "$tmp/SHA256SUMS.txt")
    got=$(sha256 "$tmp/$name.tar.gz")
    [ "$want" = "${got%% *}" ] || die "the checksum of $name.tar.gz is wrong"
    tar -xzf "$tmp/$name.tar.gz" -C "$tmp"

    # The binary has to run before it takes the place of an older one.
    mkdir -p "$bin_dir"
    new=$(mktemp "$bin_dir/.gokage.XXXXXX")
    cp "$tmp/$name/gokage" "$new"
    chmod 755 "$new"
    installed=$("$new" --version) || die "the downloaded binary does not run here"
    mv -f "$new" "$dest"
    echo "Installed $installed to $dest"

    case ":$PATH:" in
        *":$bin_dir:"*) ;;
        *) echo "Add it to your PATH: export PATH=\"$bin_dir:\$PATH\"" ;;
    esac
    has go || echo "Warning: gokage needs the go command, which is not on your PATH. Get Go from https://go.dev/dl/" >&2
}

main
