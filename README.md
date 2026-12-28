<p align="center">
  <img src="assets/banner.jpg" alt="gokage" width="900" />
</p>

<p align="center">
  <a href="https://github.com/PfauLabs/gokage/releases/latest"><img src="https://img.shields.io/github/v/release/PfauLabs/gokage?style=flat-square&color=00ADD8" alt="Latest release"></a>
  <a href="https://github.com/PfauLabs/gokage/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/PfauLabs/gokage/ci.yml?style=flat-square&label=CI" alt="CI"></a>
  <a href="#install"><img src="https://img.shields.io/badge/Go-modules%20%26%20go.work-334155?style=flat-square" alt="Go modules and go.work"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-334155?style=flat-square" alt="MIT license"></a>
</p>

<p align="center">
  <a href="#what-it-catches-that-single-package-linters-miss">Examples</a> ·
  <a href="#install">Install</a> ·
  <a href="#running-in-ci">CI</a> ·
  <a href="#on-real-go-repositories">Repos</a> ·
  <a href="#how-it-works">How it works</a> ·
  <a href="#configuration-and-suppressions">Config</a> ·
  <a href="#limitations-and-when-to-skip-it">Limitations</a>
</p>

gokage is a whole-module and `go.work` linter for Go, [tested across roughly 9,500 real repositories](#on-real-go-repositories). It type-checks every package and test file with `go/types`, merges one call and reference graph, and catches dead code, broken error handling, and cross-package copies that single-package checks miss. There is no LLM in it, and the same code always produces the same output.

We built it for code written by coding agents, and ended up finding plenty of the same issues in hand-written Go ([counts by project](docs/benchmarks.md#findings-by-project)). The name plays on Go and *Gokage* (五影), the Five Kage from Naruto: *go* is five and *kage* is shadow, for the bugs and dead code hiding between packages.

## What it catches that single-package linters miss

### Dead production code kept alive by tests

Prometheus has a method that computes the shard key of a series, with a doc comment and unit tests:

```go
// shardKey returns the cached shard routing key for ref, or ref when custom
// label-based sharding is disabled or ref matched none of shardByLabels.
func (t *QueueManager) shardKey(ref chunks.HeadSeriesRef) uint64 {
```

```text
error[unwired-code]: `storage/remote.QueueManager.shardKey` is only used by tests (2 test references)
    --> storage/remote/queue_manager.go:1773:24
     |
1773 | func (t *QueueManager) shardKey(ref chunks.HeadSeriesRef) uint64 {
     |                        ^^^^^^^^
     = evidence: 2 test references and no production use; the first is at storage/remote/queue_manager_shard_labels_test.go:268:35
     = fix: delete `storage/remote.QueueManager.shardKey`, or move it into a _test.go file if the tests need it; or call it from production code
     = legit if: `storage/remote.QueueManager.shardKey` is used where gokage cannot see, such as by reflection, through a plugin or in another build configuration; then add `//gokage:ignore unwired-code <reason>`
```

Production code gets the key from `resolveShardKey` in another file. The test exercises a stale copy, so a bug in the real path would never trip it.

### Copy-pasted helpers across packages

In GitHub's `gh`, `pr view` carries its own copy of a helper from a package it already imports:

```text
warning[duplicate-body]: `pkg/cmd/pr/shared.PrStateWithDraft`, `pkg/cmd/pr/view.prStateWithDraft` have the same signature and body
   --> pkg/cmd/pr/view/view.go:503:6
    |
503 | func prStateWithDraft(pr *api.PullRequest) string {
    |      ^^^^^^^^^^^^^^^^
    = evidence: here: `pkg/cmd/pr/view.prStateWithDraft`
    = evidence: pkg/cmd/pr/shared/display.go:20:6: `pkg/cmd/pr/shared.PrStateWithDraft`
    = fix: delete `pkg/cmd/pr/view.prStateWithDraft` and call `pkg/cmd/pr/shared.PrStateWithDraft` instead (import `github.com/cli/cli/v2/pkg/cmd/pr/shared`)
    = legit if: the copies must be able to change apart, for example because each follows its own external format; then add `//gokage:ignore duplicate-body <reason>`
```

### More examples

<details>
<summary><img src="https://img.shields.io/static/v1?label=warning&message=dead-channel&color=ca8a04&style=flat-square" alt="warning: dead-channel"> &nbsp;<b>Channels used on one side only</b></summary>

<br>

The compiler sees a channel field used and stays silent. Across all packages, gokage checks whether anything actually sends on or closes a channel that a goroutine waits on:

```go
type Pump struct {
	// stop is made and waited for. Close has forgotten it.
	stop chan struct{}
```

```text
warning[dead-channel]: code waits for the channel `internal/pump.Pump.stop`, but nothing sends on it or closes it
  --> internal/pump/pump.go:17:2
   |
17 |     stop chan struct{}
   |     ^^^^
   = evidence: it waits at internal/pump/pump.go:47:12
   = evidence: only tests do
   = fix: close `internal/pump.Pump.stop` or send on it where the thing happens that the code waits for, or delete it with that code
   = legit if: the code for the other side is about to come; then add `//gokage:ignore dead-channel <reason>`
```

</details>

<details>
<summary><img src="https://img.shields.io/static/v1?label=warning&message=answers-twice&color=ca8a04&style=flat-square" alt="warning: answers-twice"> &nbsp;<b>HTTP handlers that keep running after an error</b></summary>

<br>

A missing `return` after `http.Error` lets the handler continue with a refused request and write a second response:

```go
func set(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
	}
```

```text
warning[answers-twice]: `main.set` goes on after it has answered with a failure
  --> main.go:23:3
   |
23 |         http.Error(w, "use POST", http.StatusMethodNotAllowed)
   |         ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
   = evidence: the branch ends with `http.Error(w, "use POST", http.StatusMethodNotAllowed)` and does not return
   = evidence: `net/http.Error` answers the same request again after it
   = fix: in `main.set`, return after `http.Error(w, "use POST", http.StatusMethodNotAllowed)`
   = legit if: both calls belong to one answer; then add `//gokage:ignore answers-twice <reason>`
```

</details>

<details>
<summary><img src="https://img.shields.io/static/v1?label=warning&message=forgotten-rename&color=ca8a04&style=flat-square" alt="warning: forgotten-rename"> &nbsp;<b>Copied lines with one name left unchanged (experimental)</b></summary>

<br>

In immudb, the lines that print one setting were copied for another one, and a name inside them was left unchanged, so `read-tx-pool-size` prints `max-commit-concurrency`:

```text
warning[forgotten-rename]: the code asks for `ReadTxPoolSize` and then uses `settings.MaxConcurrency`, like its neighbour
   --> cmd/immuadmin/command/database.go:883:2
    |
883 |     if settings.ReadTxPoolSize != nil {
    |     ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
    = evidence: `settings.MaxConcurrency` has its own place at cmd/immuadmin/command/database.go:870:2
    = evidence: there is `settings.ReadTxPoolSize` of the same type, and nothing here uses it
    = fix: write `settings.ReadTxPoolSize`
    = legit if: both are meant to have the same value; then add `//gokage:ignore forgotten-rename <reason>`
```

</details>

### 30+ rules

Rules are split into three profiles:

- `--profile slop` (errors by default): `unwired-code` for production declarations that nothing reaches or only tests call.
- `--profile architecture` (warnings by default): checks across error handling (`silent-error`, `false-success`, `answers-twice`, `unchecked-status`, `never-matching-error`, `stringly-matched-error`, `log-and-return`), dead or broken wiring (`dead-channel`, `unset-field`, `write-only-field`, `inert-config-field`, `phantom-setting`, `one-sided-context-key`, `unfed-metric`, `unproduced-variant`, `unused-interface-method`, `invariant-argument`, `forwarding-wrapper`), duplication and clarity (`duplicate-body`, `repeated-logic`, `stdlib-reimplementation`, `printed-pointer`, `untyped-json`), docs (`phantom-reference`, `phantom-example`), and tests (`mock-only-test`, `assertless-test`).
- `--profile experimental` (opt-in warnings): rules like `phantom-command`, `never-registered`, and `forgotten-rename`, held back until enough findings are judged at 0.80 precision or above.

See [`docs/rules.md`](docs/rules.md) for the full rule list, promotion bar, and individual rule pages.

## Install

gokage invokes the `go` command to discover packages, so Go needs to be installed and the project has to compile, tests included. If compilation fails, gokage prints compiler errors and reports no findings.

```bash
# Go
go install github.com/PfauLabs/gokage@latest

# macOS / Linux (Homebrew)
brew install PfauLabs/tap/gokage

# macOS / Linux (shell)
curl -fsSL https://github.com/PfauLabs/gokage/releases/latest/download/install.sh | sh

# Nix
nix run github:PfauLabs/gokage -- check .
```

```powershell
# Windows (PowerShell)
irm https://github.com/PfauLabs/gokage/releases/latest/download/install.ps1 | iex
```

Run from a module or workspace root:

```bash
gokage check --profile slop   # error rules only
gokage check                  # slop errors + architecture warnings
gokage check --profile all    # every rule, including experimental
gokage fix --dry-run          # preview what would be deleted
gokage fix
```

Exit code is `0` with no findings, `1` with findings, and `2` on error. `--format json` and `--format sarif` are available for scripts and code scanning.

`gokage fix` deletes unused declarations along with their doc comments and any imports only they needed. It then builds and vets the result, tests included, and puts back anything the project turned out to need. On Charm's `crush`, which has 270 findings, it cleaned up 151 automatically. Read the diff before committing, since some deleted code may still be waiting for a caller.

## Running in CI

The GitHub Action (`gokage-lint`) installs the pinned release, runs `gokage check`, and posts findings as pull request annotations. All inputs are in [`action.yml`](action.yml):

```yaml
- uses: actions/checkout@v7
- uses: actions/setup-go@v7
  with:
    go-version-file: go.mod
- uses: PfauLabs/gokage@v0.7.0
  # with:
  #   path: .                              # module or workspace directory
  #   profile: slop                        # slop, architecture, experimental, or all
  #   only: unwired-code,duplicate-body
  #   ignore: repeated-logic
  #   baseline: gokage-baseline.json       # fail only on new findings
  #   since: HEAD^                         # report only what the PR adds; needs fetch-depth: 2
  #   sarif: gokage.sarif                  # upload with github/codeql-action/upload-sarif
  #   fail-on-findings: false              # annotate PR without failing the step
```

Put shared rule settings in `gokage.toml` to keep local runs and CI in sync.

On an existing codebase, `--since` reports only what a branch adds. gokage checks the whole project twice, now and as it was when the branch left `origin/main`, so it also catches when a change in one file leaves code in another file unused:

```bash
gokage check --since origin/main
```

In a pull request, use `since: HEAD^` with `fetch-depth: 2` in `actions/checkout`. Without git history, record current findings once and fail CI only on new ones:

```bash
gokage check --write-baseline gokage-baseline.json
gokage check --baseline gokage-baseline.json
```

## On real Go repositories

Empty-cache vs cached re-run times in seconds (median of three runs on an Apple M5 Pro that was busy with other work). Line counts exclude blank lines and tests, and dependencies were downloaded beforehand.

| Project | Lines of Go | Empty cache | Cached | Peak memory |
|---|---:|---:|---:|---:|
| `miniflux/v2` | 40,000 | 0.5 s | 0.05 s | 0.4 GB |
| `etcd-io/etcd` | 109,000 | 0.7 s | 0.1 s | 0.6 GB |
| `cli/cli` (`gh`) | 128,000 | 0.9 s | 0.1 s | 0.5 GB |
| `prometheus/prometheus` | 170,000 | 1.8 s | 0.1 s | 1.5 GB |
| `kubernetes/kubernetes` | 2,184,000 | 7.0 s | 0.9 s | 3.2 GB |

To measure precision, we froze builds and ran them on roughly 9,500 held-out Go repositories the rules had not been tuned on, including go-redis, k9s, rqlite, nats-server, wazero, imgproxy, and mariadb-operator; the newest 4,910 were picked by hash from GitHub search. Coding agents told to prove each finding wrong judged samples one by one, counting a finding as right only if a maintainer would accept a change for it. Every verdict and reason is in [`labels-heldout.tsv`](scripts/corpus/labels-heldout.tsv).

A rule needs at least 0.80 precision and 30 judged findings across rounds to run by default; 12 rules failed that bar and were deleted. On recall, judges read 26 random packages by hand and found 39 pieces of dead or copied code; gokage had caught 25 of them. Since then it stopped reporting exported names other modules can import, so it misses more unless `public = "none"` is set. Earlier rounds and raw counts across 5.2M LOC are in [`docs/benchmarks.md`](docs/benchmarks.md).

<details>
<summary><b>Per-rule held-out precision table</b></summary>

<br>

| Rule | Right | Judged | Precision | 95% interval |
|---|---:|---:|---:|---|
| `unchecked-status` | 16 | 16 | 1.00 | 0.81 to 1.00 |
| `answers-twice` | 12 | 12 | 1.00 | 0.76 to 1.00 |
| `forwarding-wrapper` | 12 | 12 | 1.00 | 0.76 to 1.00 |
| `printed-pointer` | 12 | 12 | 1.00 | 0.76 to 1.00 |
| `stdlib-reimplementation` | 12 | 12 | 1.00 | 0.76 to 1.00 |
| `dead-channel` | 10 | 10 | 1.00 | 0.72 to 1.00 |
| `phantom-setting` | 10 | 10 | 1.00 | 0.72 to 1.00 |
| `repeated-logic` | 24 | 25 | 0.96 | 0.80 to 0.99 |
| `unset-field` | 47 | 49 | 0.96 | 0.86 to 0.99 |
| `duplicate-body` | 38 | 40 | 0.95 | 0.83 to 0.99 |
| `write-only-field` | 19 | 20 | 0.95 | 0.76 to 0.99 |
| `mock-only-test` | 16 | 17 | 0.94 | 0.73 to 0.99 |
| `silent-error` | 60 | 64 | 0.94 | 0.85 to 0.98 |
| `invariant-argument` | 13 | 14 | 0.93 | 0.69 to 0.99 |
| `unwired-code` | 37 | 40 | 0.93 | 0.80 to 0.97 |
| `log-and-return` | 24 | 26 | 0.92 | 0.76 to 0.98 |
| `unused-interface-method` | 11 | 12 | 0.92 | 0.65 to 0.99 |
| `assertless-test` | 36 | 40 | 0.90 | 0.77 to 0.96 |
| `unproduced-variant` | 18 | 20 | 0.90 | 0.70 to 0.97 |
| `inert-config-field` | 26 | 29 | 0.90 | 0.74 to 0.96 |
| `phantom-example` | 28 | 31 | 0.90 | 0.75 to 0.97 |
| `one-sided-context-key` | 33 | 37 | 0.89 | 0.75 to 0.96 |
| `never-matching-error` | 50 | 57 | 0.88 | 0.77 to 0.94 |
| `unfed-metric` | 26 | 30 | 0.87 | 0.70 to 0.95 |
| `phantom-reference` | 60 | 70 | 0.86 | 0.76 to 0.92 |
| `untyped-json` | 25 | 30 | 0.83 | 0.66 to 0.93 |
| `stringly-matched-error` | 15 | 18 | 0.83 | 0.61 to 0.94 |
| `false-success` | 25 | 30 | 0.83 | 0.66 to 0.93 |
| `phantom-command` | 18 | 29 | 0.62 | 0.44 to 0.77 |
| `forgotten-rename` | 4 | 9 | 0.44 | 0.19 to 0.73 |
| `never-registered` | 0 | 3 | 0.00 | 0.00 to 0.56 |

Two of the experimental rules at the bottom were narrowed after this round to the finding patterns that held up, and are waiting for the next held-out pass.

</details>

## How it works

Phase 1 asks `go list` for all packages and type-checks changed ones from source with `go/types`. Each package turns into a compact fact file in a local cache (declarations, references, calls, and error flow), so a re-run only touches packages that changed. Importing packages are re-read when a declaration changes and stay cached after edits inside a function body.

Phase 2 merges those cached facts into one graph, loads library models from [`models/`](models/), resolves public API boundaries, and runs the selected rules. Generated files (`// Code generated ... DO NOT EDIT.`) and vendored or copied third-party code are skipped. [`docs/design.md`](docs/design.md) covers the tradeoffs and ideas that did not work out.

## Configuration and suppressions

No config file is needed. Put a `gokage.toml` at the module root or beside `go.work` to customize rules, paths, build tags, or public API:

```toml
profile = ["slop", "architecture"]
ignore = ["duplicate-body"]
exclude_paths = ["third_party/**", "examples/**"]
tags = ["integration"]

[api]
public = "auto"
```

Inline suppressions require a reason. Bare comments are ignored, and stale suppressions that no longer match a finding are reported:

```go
//gokage:ignore silent-error the next backup writes the file again
os.WriteFile("state", nil, 0o600)

//gokage:ignore-file answers-twice legacy handler protocol
```

<details>
<summary><b>Per-rule overrides &amp; custom library models</b></summary>

<br>

Individual rules can be toggled or scoped to specific paths:

```toml
[rules.unwired-code]
enabled = true
exclude_paths = ["cmd/experiments/**"]
```

Project-local library models extend the built-in packs under [`models/`](models/):

```toml
[models.errors]
harmless = ["(*example.com/app/cache.Cache).Warm", "example.com/app/metrics.*"]
serious = ["example.com/app/ledger.Append"]

[models.config]
decoders = ["example.com/confkit.Load"]
```

</details>

See [`docs/configuration.md`](docs/configuration.md) for rule options, model tables, and CLI flags.

## Using with coding agents

For coding agents, `--format json` outputs structured findings with `evidence`, `fix`, `legit_if`, and a symbol-keyed `fingerprint`. Our [`deslop-linters` plugin](https://github.com/PfauLabs/linters-agent-plugins) runs `gokage check` after Go edits, fixes reported issues instead of muting them, and asks before making changes outside the current task:

```bash
# Claude Code
claude plugin install deslop-linters --marketplace PfauLabs/linters-agent-plugins

# Codex
codex plugin marketplace add PfauLabs/linters-agent-plugins && codex plugin add deslop-linters@deslop-linters

# Antigravity
agy plugin install https://github.com/PfauLabs/linters-agent-plugins
```

Then run `/deslop-linters:setup` in the project (`$deslop-linters:setup` in Codex) to install gokage.

Without the plugin, add one line to `AGENTS.md` or `CLAUDE.md`:

> After changing Go code, run `gokage check --format json` and fix what it reports. Add `//gokage:ignore <rule> <reason>` only if the `legit_if` of the finding is true.

## Limitations and when to skip it

If you maintain a small single-package library, gokage will not add much over `go vet` and `staticcheck`, because exported library APIs are left alone.

gokage runs alongside `go vet`, [staticcheck](https://staticcheck.dev), and [golangci-lint](https://golangci-lint.run); this repository runs all three on itself. For reachability from `main` alone, the Go team maintains [deadcode](https://pkg.go.dev/golang.org/x/tools/cmd/deadcode).

Each run checks one build configuration. Files gated to another OS or architecture are not type-checked; gokage collects identifier names from them so a function used from `_windows.go` does not look dead on macOS. That also means a dead function can hide behind the same name in another platform's file until you run `GOOS=windows gokage check`.

Methods invoked by computed name through reflection look unused. Because nothing in a Go module declares whether other repositories import it, gokage leaves exported names alone whenever they could be imported (in applications as well as libraries) and prints how many of them the module never uses. If nobody imports your packages, set `public = "none"` under `[api]` in `gokage.toml`.

Code built up across several pull requests can trigger `unwired-code` too. AdGuard Home was mid-migration on its DHCP server during an earlier held-out round, and four wrong `unwired-code` findings came from that work.

## Related and license

gokage uses `go/types` and [golang.org/x/tools/go/ssa](https://pkg.go.dev/golang.org/x/tools/go/ssa).

Part of the [Pfau Labs linters](https://github.com/orgs/PfauLabs/repositories?q=topic:deslop) alongside [`korsai`](https://github.com/PfauLabs/korsai) (Rust), [`tsuka`](https://github.com/PfauLabs/tsuka) (TypeScript), [`kotachi`](https://github.com/PfauLabs/kotachi) (Kotlin), and [`jakiri`](https://github.com/PfauLabs/jakiri) (Java). Notes for contributors are in [`AGENTS.md`](AGENTS.md). Licensed under [MIT](LICENSE).
