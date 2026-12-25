# Releasing

A release is one run of the Release workflow. Nobody edits a version, cuts a changelog heading or pushes a tag by hand.

```bash
gh workflow run release.yml --repo PfauLabs/gokage -f version=0.1.0
```

Before that, `main` must be green, and `[Unreleased]` in `CHANGELOG.md` must have at least one entry.

## Before the first release

The owner does these steps once. Keys go from your machine to GitHub; never paste one into a chat, an issue or a file of the repository.

1. Create the repository `PfauLabs/gokage` and make it public. `go install`, the install scripts and Homebrew cannot read a private one.
2. In Settings → Actions → General, allow actions from outside GitHub. The workflows use `taiki-e/install-action` and `DeterminateSystems/nix-installer-action`. The default workflow permission can stay "Read repository contents": the one job that writes asks for it.
3. The release pushes the changelog commit to `main` as `github-actions[bot]`. A branch rule on `main` that demands pull requests or status checks would stop that push. `korsai` has no such rule either.
4. Give the workflow a key for the Homebrew tap:

   ```bash
   ssh-keygen -t ed25519 -N '' -C 'gokage release' -f gokage_tap
   gh repo deploy-key add gokage_tap.pub --repo PfauLabs/homebrew-tap --title 'gokage release' --allow-write
   gh secret set HOMEBREW_TAP_DEPLOY_KEY --repo PfauLabs/gokage < gokage_tap
   rm gokage_tap gokage_tap.pub
   ```

   Without the secret the release works, but skips Homebrew with a warning.
5. Optional: turn on release immutability in the settings of the repository. GitHub then refuses to move the tag of a release or to change its files.
6. Create the labels that the issue forms use: `bug` and `enhancement` exist in every new repository, `false-positive` and `false-negative` do not.

   ```bash
   gh label create false-positive --repo PfauLabs/gokage
   gh label create false-negative --repo PfauLabs/gokage
   ```

There is no other secret.

Pictures that the README still lacks:

1. A recording of a terminal: `go vet` and `go test` pass, `gokage check` finds something, `gokage fix` deletes it.
2. A bar chart of findings per 1000 lines, from the table in [benchmarks.md](benchmarks.md), for light and dark mode.
3. A drawing of the two steps: packages to facts, facts to one graph and the rules.

Badges for the release, CI and the licence work once the repository is public.

## What the workflow does

1. It cuts the changelog, checks that the version is free, extracts the release notes and runs `just check`.
2. It builds the archives of all six platforms on one Linux runner. Linux amd64, Linux arm64 and Windows amd64 run and install their archive. For macOS the build checks the signature of the arm64 binary, and no job waits for a macOS runner.
3. It commits the changelog to `main`. If `main` has moved since step 1, it stops instead.
4. It creates the tag and the GitHub release together, after all files are uploaded.
5. It updates the formula in `PfauLabs/homebrew-tap`.

If a run fails before step 4, fix the cause and start the workflow again with the same version. If only the Homebrew job fails, use "Re-run failed jobs".

A version such as `0.2.0-rc.1` becomes a prerelease. The install scripts, `go install ...@latest` and Homebrew pass over it.

Every new Go release needs a new gokage: a binary built with an older Go cannot read what a newer one compiles. Raise the `toolchain` line of `go.mod`, not the `go` line, and release. From 2.0.0 on, Go wants `/v2` at the end of the module path; the workflow refuses such a version until `go.mod` has it.

## Scripts

All are in `.github/scripts`.

| Script | What it does |
|---|---|
| `cut-changelog.sh` | Turns `[Unreleased]` into the section of the version and updates the links |
| `check-version.sh` | Refuses a version that has a tag or a release, or does not fit the module path |
| `release-notes.sh` | Prints the section of a version |
| `build-release.sh` | Builds and packs all platforms, writes `SHA256SUMS.txt`, runs `check-archives.py` |
| `check-archives.py` | Looks for local paths in the archives and checks the macOS signature |
| `smoke-test.sh` | Runs an archive with an empty home and only Go on `PATH`, then without Go |
| `test-install.sh`, `test-install.ps1` | Run the install scripts against `fake-release-server.py` |
| `sync-release-meta.sh` | Writes the Homebrew formula from `SHA256SUMS.txt` |

To try them on your machine, for example on a Mac:

```bash
.github/scripts/build-release.sh 0.0.0 dist
.github/scripts/smoke-test.sh dist/gokage-0.0.0-darwin-arm64.tar.gz
.github/scripts/test-install.sh dist/gokage-0.0.0-darwin-arm64.tar.gz
```

## Nix

`vendorHash` in `flake.nix` changes with `go.sum`, and the Nix workflow fails when it is stale. The log of the failed build prints the new hash. `nix flake update` moves nixpkgs forward, which brings a newer Go.

## Taking a version back

A published version cannot be replaced. `proxy.golang.org` and `sum.golang.org` keep what they saw first, so a moved tag gives users a checksum error, and a deleted one stays installable. Release a fix instead and retract the bad version:

1. Add it to `go.mod`, with a reason that `go` shows to users:

   ```
   retract v0.3.0 // reports correct code as unwired
   ```

2. Record the fix and the retraction in the changelog and release the next version. Go reads retractions from the newest version, so this works only once that one is out.
3. Mark the bad release in its notes: `gh release edit v0.3.0 --notes-file ...`.

`go install ...@latest` and `go get` then skip the version. Homebrew and the install scripts already use the new one.
