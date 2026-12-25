#!/usr/bin/env bash
#
# Writes the Homebrew formula of a published release: sync-release-meta.sh <version>
#
# TAP_DEPLOY_KEY is the private half of a deploy key that may write to the tap.
set -euo pipefail

version=${1:?usage: sync-release-meta.sh <version>}
repo=${GITHUB_REPOSITORY:?}
tap=${repo%/*}/homebrew-tap
base=https://github.com/$repo/releases/download/v$version

case "$version" in
    *-*)
        echo "$version is a prerelease; Homebrew does not get it."
        exit 0
        ;;
esac
if [ -z "${TAP_DEPLOY_KEY:-}" ]; then
    echo "::warning::HOMEBREW_TAP_DEPLOY_KEY is not set; $tap stays as it is."
    exit 0
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
gh release download "v$version" --repo "$repo" --pattern SHA256SUMS.txt --dir "$work"
sha() {
    awk -v file="gokage-$version-$1.tar.gz" '$2 == file { print $1; found = 1 } END { exit !found }' \
        "$work/SHA256SUMS.txt"
}
darwin_arm64=$(sha darwin-arm64)
darwin_amd64=$(sha darwin-amd64)
linux_arm64=$(sha linux-arm64)
linux_amd64=$(sha linux-amd64)

(umask 077 && printf '%s\n' "$TAP_DEPLOY_KEY" >"$work/key")
# GitHub's published host key, so that nothing is trusted on first use.
echo "github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl" >"$work/known_hosts"
export GIT_SSH_COMMAND="ssh -i $work/key -o IdentitiesOnly=yes -o UserKnownHostsFile=$work/known_hosts"

git clone --quiet "git@github.com:$tap.git" "$work/tap"
cd "$work/tap"
mkdir -p Formula
cat >Formula/gokage.rb <<FORMULA
class Gokage < Formula
  desc "Whole-module Go linter against AI slop"
  homepage "https://github.com/$repo"
  version "$version"
  license "MIT"

  on_macos do
    on_arm do
      url "$base/gokage-$version-darwin-arm64.tar.gz"
      sha256 "$darwin_arm64"
    end
    on_intel do
      url "$base/gokage-$version-darwin-amd64.tar.gz"
      sha256 "$darwin_amd64"
    end
  end

  on_linux do
    on_arm do
      url "$base/gokage-$version-linux-arm64.tar.gz"
      sha256 "$linux_arm64"
    end
    on_intel do
      url "$base/gokage-$version-linux-amd64.tar.gz"
      sha256 "$linux_amd64"
    end
  end

  def install
    bin.install "gokage"
  end

  def caveats
    <<~TEXT
      gokage runs the go command. If you do not have Go yet:
        brew install go
    TEXT
  end

  test do
    assert_match "gokage #{version}", shell_output("#{bin}/gokage --version")
  end
end
FORMULA

git add Formula/gokage.rb
if git diff --cached --quiet; then
    echo "The formula is up to date."
    exit 0
fi
git config user.name 'github-actions[bot]'
git config user.email '41898282+github-actions[bot]@users.noreply.github.com'
git commit --quiet -m "gokage v$version"
# The other linters push to the same tap.
git push origin HEAD:main || { git pull --rebase origin main && git push origin HEAD:main; }
