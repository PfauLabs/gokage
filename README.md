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
  <a href="#on-real-go-repositories">Benchmarks</a> ·
  <a href="#how-it-works">How it works</a> ·
  <a href="#configuration-and-suppressions">Config</a> ·
  <a href="#limitations-and-when-to-skip-it">Limitations</a>
</p>

gokage is a linter for Go that loads a whole module or `go.work` workspace at once. It type-checks every package and test file with `go/types` into a single call and reference graph, so it catches dead functions kept alive by tests, copied helpers across packages, write-only fields, and broken error chains.

When `unused` sees an exported function, it cannot know whether another package calls it, so it stays quiet. gokage has the whole module loaded and works out which packages other repositories can import. There is no LLM in it, and the same code always produces the same output.

We built it for code that coding agents leave behind, and it turns up the same problems in hand-written Go; see [the counts by project](docs/benchmarks.md#findings-by-project). The name plays on Go and *Gokage* (五影), the Five Kage from Naruto: *go* is five and *kage* is shadow, after the bugs and structural mess sitting in the shadows between packages.

## What it catches that single-package linters miss

### Dead production code kept alive by tests

Prometheus has a method that computes the shard key of a series, complete with a doc comment and unit tests:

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

Production code gets the key from `resolveShardKey` in another file. The test passes against a stale copy of the sharding logic, and a bug in the real path would never trip it.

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

### Another example

<details>
<summary><img src="https://img.shields.io/static/v1?label=warning&message=error-source-erasure&color=ca8a04&style=flat-square" alt="warning: error-source-erasure"> &nbsp;<b>Erased error causes across files (experimental)</b></summary>

<br>

In Caddy, one function formats an error with `%v`. Further up the call chain, in a different file, a caller checks `errors.Is(err, context.Canceled)`, which is always false for that error:

```text
warning[error-source-erasure]: `modules/caddytls.generateAndStoreECHConfig` keeps only the text of an error, and a function literal in `modules/caddytls.TLS.Start` asks for `context.Canceled` later
   --> modules/caddytls/ech.go:676:23
    |
676 |         return echConfig{}, fmt.Errorf("generating unique config ID: %v", err)
    |                             ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
    = evidence: `context.Canceled` can come from `(context.Context).Err` at modules/caddytls/ech.go:1180:19; modules/caddytls/tls.go:471:11 asks for it with `errors.Is`, which never finds it behind `fmt.Errorf` with `%v`
    = fix: in `modules/caddytls.generateAndStoreECHConfig`, write `%w` instead of `%v` for the error in `fmt.Errorf`
    = legit if: callers of `modules/caddytls.generateAndStoreECHConfig` must not learn about `context.Canceled`; then add `//gokage:ignore error-source-erasure <reason>`
```

</details>

### 31 rules

Twenty-two rules run by default across `slop` and `architecture`, and nine stay in `experimental` because too many of their findings were wrong or too few have been judged. [docs/rules.md](docs/rules.md) has the promotion bar and each rule's blind spots.

| Rule | Profile | What it catches |
|---|---|---|
| [`unwired-code`](docs/rules/unwired-code.md) | `slop` | Production code that nothing reaches, or only tests do |
| [`silent-error`](docs/rules/silent-error.md) | `architecture` | Errors lost where the code does not show it, such as a loop without `rows.Err()` |
| [`answers-twice`](docs/rules/answers-twice.md) | `architecture` | HTTP handlers that go on after they have answered with a failure |
| [`unchecked-status`](docs/rules/unchecked-status.md) | `architecture` | HTTP answers saved or decoded without a look at the status |
| [`unset-field`](docs/rules/unset-field.md) | `architecture` | Struct fields that the code reads and nothing ever sets |
| [`inert-config-field`](docs/rules/inert-config-field.md) | `architecture` | Settings and flags that the program accepts and nothing reads |
| [`dead-channel`](docs/rules/dead-channel.md) | `architecture` | Channels that the code waits for and nothing closes, or that nothing receives from |
| [`unfed-metric`](docs/rules/unfed-metric.md) | `architecture` | Prometheus metrics that the code registers and never updates |
| [`unproduced-variant`](docs/rules/unproduced-variant.md) | `architecture` | Constants that the code checks for and nothing ever produces |
| [`stringly-matched-error`](docs/rules/stringly-matched-error.md) | `architecture` | Code that searches the text of the project's own errors, as in `strings.Contains(err.Error(), ...)` |
| [`log-and-return`](docs/rules/log-and-return.md) | `architecture` | Errors logged and returned, then logged again by a caller |
| [`duplicate-body`](docs/rules/duplicate-body.md) | `architecture` | Functions with the same signature and body |
| [`repeated-logic`](docs/rules/repeated-logic.md) | `architecture` | Functions that differ in a few places, and blocks that several functions repeat |
| [`stdlib-reimplementation`](docs/rules/stdlib-reimplementation.md) | `architecture` | Helpers that do what a function of the standard library does |
| [`printed-pointer`](docs/rules/printed-pointer.md) | `architecture` | Pointers to a number, a text or a bool that are printed as an address |
| [`untyped-json`](docs/rules/untyped-json.md) | `architecture` | Decoded data in a `map[string]any` that the code reads by fixed keys |
| [`mock-only-test`](docs/rules/mock-only-test.md) | `architecture` | Tests that never reach production code of the project |
| [`assertless-test`](docs/rules/assertless-test.md) | `architecture` | Tests that can only fail by panicking |
| [`write-only-field`](docs/rules/write-only-field.md) | `architecture` | Struct fields that the code sets and never reads, or never uses |
| [`unused-interface-method`](docs/rules/unused-interface-method.md) | `architecture` | Interface methods that nobody calls through the interface |
| [`invariant-argument`](docs/rules/invariant-argument.md) | `architecture` | Parameters that every call leaves empty or sets to the same bool |
| [`forwarding-wrapper`](docs/rules/forwarding-wrapper.md) | `architecture` | Unexported functions that only call another function with the same parameters |

<details>
<summary><b>9 experimental rules</b></summary>

<br>

| Rule | What it catches |
|---|---|
| [`single-impl-interface`](docs/rules/single-impl-interface.md) | Internal interfaces with one implementation and no test double |
| [`phantom-setting`](docs/rules/phantom-setting.md) | Flags in the documentation and variables in `.env.example` that no code knows |
| [`incomplete-copy`](docs/rules/incomplete-copy.md) | Functions that copy or compare a struct field by field and leave one out |
| [`one-sided-context-key`](docs/rules/one-sided-context-key.md) | Values that the code asks a context for and nothing puts there, or the other way round |
| [`never-registered`](docs/rules/never-registered.md) | Prometheus metrics that the code updates and never registers, and cobra commands that it never adds |
| [`swapped-arguments`](docs/rules/swapped-arguments.md) | Calls in which two arguments carry the names of each other's parameters |
| [`false-success`](docs/rules/false-success.md) | Code that drops the error of a write and then says that it has worked |
| [`dropped-error`](docs/rules/dropped-error.md) | Errors dropped with `_ =` or `return nil` where it may matter |
| [`error-source-erasure`](docs/rules/error-source-erasure.md) | Errors formatted into text although a caller checks for them with `errors.Is` or `errors.As` |

</details>

## Install

gokage invokes the `go` command to discover packages, so Go needs to be installed and the project has to compile, tests included. If compilation fails, gokage prints the compiler errors and reports no findings.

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
gokage check                          # the 22 rules that run by default
gokage check --profile all            # every rule, including experimental
gokage check --only silent-error
gokage fix --dry-run                  # preview what would be deleted
gokage fix
```

Exit code is `0` with no findings, `1` with findings, and `2` on error. `--format json` and `--format sarif` are available for scripts and code scanning.

`gokage fix` deletes unused declarations along with their doc comments and any imports only they needed. It then builds and vets the result, tests included, and puts back anything the project turned out to need. On Charm's `crush`, which has 270 findings, it cleaned up 151 automatically. Read the diff before committing, since some deleted code may still be waiting for a caller.

## Running in CI

The GitHub Action installs the release, runs `gokage check`, and reports findings as pull request annotations. All inputs are listed in [`action.yml`](action.yml):

```yaml
- uses: actions/checkout@v7
- uses: actions/setup-go@v7
  with:
    go-version-file: go.mod
- uses: PfauLabs/gokage@v0.3.0
  # with:
  #   path: .
  #   profile: slop
  #   only: unwired-code,duplicate-body
  #   ignore: repeated-logic
  #   baseline: gokage-baseline.json
  #   sarif: gokage.sarif
  #   fail-on-findings: false
```

On a repository that already has findings, record them once and fail CI only on new ones:

```bash
gokage check --write-baseline gokage-baseline.json
gokage check --baseline gokage-baseline.json
```

## On real Go repositories

### Speed

Median of three runs in seconds on an Apple M5 Pro that was busy with other work. "Cached" is a second run with nothing changed. Line counts exclude blank lines and tests, and dependencies were downloaded beforehand.

| Project | Lines of Go | Empty cache | Cached | Peak memory |
|---|---:|---:|---:|---:|
| miniflux | 40,000 | 0.5 | 0.05 | 0.4 GB |
| etcd | 109,000 | 0.7 | 0.1 | 0.6 GB |
| gh | 128,000 | 0.9 | 0.1 | 0.5 GB |
| Prometheus | 170,000 | 1.8 | 0.1 | 1.5 GB |
| Kubernetes | 2,184,000 | 7.0 | 0.9 | 3.2 GB |

### Precision

We froze a build, ran it on projects the rules had not been tuned on (about 1,800 so far, including go-redis, k9s, rqlite, nats-server, wazero, imgproxy and mariadb-operator), and had a sample of findings judged one by one. A finding counted as right if a maintainer would accept a change for it. The judges were coding agents told to prove each finding wrong, and every verdict with its reason is in [`labels-heldout.tsv`](scripts/corpus/labels-heldout.tsv).

| Rule | Right | Judged | Precision | 95% interval |
|---|---:|---:|---:|---|
| `unchecked-status` | 16 | 16 | 1.00 | 0.81 to 1.00 |
| `answers-twice` | 12 | 12 | 1.00 | 0.76 to 1.00 |
| `forwarding-wrapper` | 12 | 12 | 1.00 | 0.76 to 1.00 |
| `printed-pointer` | 12 | 12 | 1.00 | 0.76 to 1.00 |
| `stdlib-reimplementation` | 12 | 12 | 1.00 | 0.76 to 1.00 |
| `dead-channel` | 10 | 10 | 1.00 | 0.72 to 1.00 |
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
| `unfed-metric` | 26 | 30 | 0.87 | 0.70 to 0.95 |
| `untyped-json` | 25 | 30 | 0.83 | 0.66 to 0.93 |
| `stringly-matched-error` | 15 | 18 | 0.83 | 0.61 to 0.94 |
| `one-sided-context-key` | 8 | 10 | 0.80 | 0.49 to 0.94 |
| `single-impl-interface` | 33 | 45 | 0.73 | 0.59 to 0.84 |
| `error-source-erasure` | 9 | 13 | 0.69 | 0.42 to 0.87 |
| `never-registered` | 8 | 12 | 0.67 | 0.39 to 0.86 |
| `dropped-error` | 11 | 20 | 0.55 | 0.34 to 0.74 |
| `false-success` | 4 | 8 | 0.50 | 0.22 to 0.78 |
| `swapped-arguments` | 2 | 4 | 0.50 | 0.15 to 0.85 |
| `incomplete-copy` | 4 | 10 | 0.40 | 0.17 to 0.69 |
| `phantom-setting` | 5 | 14 | 0.36 | 0.16 to 0.61 |

To run by default, a rule needs at least 0.80 precision here and 30 judged findings across all rounds. The table has the last round of each rule. The newest 787 projects were picked by a hash from GitHub search results, in two groups. On the first one `unchecked-status` failed with 9 of 12: it also reported functions that give up quietly whatever goes wrong. It leaves those alone now, and the second group gave 16 of 16. `phantom-setting` got 5 of 14 on the first group and stays off, and so does `single-impl-interface` with 33 of 45. Four rules covering database queries, connections, and input never got close (14 of 48 combined), so we deleted them. Earlier rounds and raw counts across 5.2M LOC are in [`docs/benchmarks.md`](docs/benchmarks.md).

On recall, judges read 26 random packages by hand and found 39 pieces of dead or copied code; gokage had caught 25 of them. It has since stopped reporting exported names that other modules can import, so it misses more of them unless you set `public = "none"`.

## How it works

gokage asks `go list` for the packages and type-checks changed ones from source with `go/types`. Each package turns into a compact fact file in a local cache (declarations, references, calls, error flow), so a re-run only touches the packages that changed. The packages that import them follow when a declaration changed, and stay cached after an edit inside a function.

Those cached facts get merged into one graph along with library models from [`models/`](models/), public API boundaries are resolved, and the selected rules run over the merged graph. [`docs/design.md`](docs/design.md) covers the tradeoffs and the ideas that did not work out.

## Configuration and suppressions

No config file is needed. Put a `gokage.toml` at the module root or beside `go.work` to change profiles, exclude paths, set build tags, mark public API packages, or add custom loggers and error helpers; [`docs/configuration.md`](docs/configuration.md) lists every key and CLI flag:

```toml
profile = ["slop", "architecture"]
ignore = ["duplicate-body"]
exclude_paths = ["third_party/**", "examples/**"]
tags = ["integration"]

[api]
public = "auto"

[models.errors]
harmless = ["example.com/app/metrics.Push"]
```

Inline suppressions require a reason. A comment without a reason is ignored, and stale comments that no longer suppress anything are reported:

```go
//gokage:ignore dropped-error the next backup writes the file again
_ = os.WriteFile("state", nil, 0o600)
```

## Using with coding agents

The [deslop-linters plugin](https://github.com/PfauLabs/linters-agent-plugins) works in Claude Code, Codex and Antigravity. After the agent changes Go code it runs `gokage check` and works through the findings. It has to give a reason for each one it suppresses, and it asks you before a fix that goes beyond its task.

```bash
# Claude Code
claude plugin install deslop-linters --marketplace PfauLabs/linters-agent-plugins

# Codex
codex plugin marketplace add PfauLabs/linters-agent-plugins && codex plugin add deslop-linters@deslop-linters

# Antigravity
agy plugin install https://github.com/PfauLabs/linters-agent-plugins
```

Then run `/deslop-linters:setup` in the project (`$deslop-linters:setup` in Codex) to install gokage.

For other agents, put this into `AGENTS.md`:

> After changing Go code, run `gokage check --format json` and fix what it reports. Add `//gokage:ignore <rule> <reason>` only if the `legit_if` of the finding is true.

## Limitations and when to skip it

If you maintain a small single-package library, gokage will not add much over `go vet` and `staticcheck`, because exported library APIs are left alone.

Each run checks one build configuration. Files gated to another OS or architecture are not type-checked; gokage collects the identifier names in them so a function used from `_windows.go` does not look dead on macOS. That also means a dead function can hide behind the same name in another platform's file until you run `GOOS=windows gokage check`.

Methods invoked by computed name through reflection look unused.

Nothing in a module says whether other repositories import it. gokage therefore leaves exported names alone when they could, in applications as well as libraries, and prints how many of them the project itself never uses. If nobody imports your packages, set `public = "none"` under `[api]` in `gokage.toml` to have them checked.

Code being built up across several pull requests can trigger `unwired-code` too. AdGuard Home is mid-migration on its DHCP server, and four wrong `unwired-code` findings in an earlier held-out round came from that work.

gokage runs alongside `go vet`, [staticcheck](https://staticcheck.dev), and [golangci-lint](https://golangci-lint.run); this repository runs all three on itself. For reachability from `main` alone, the Go team maintains [deadcode](https://pkg.go.dev/golang.org/x/tools/cmd/deadcode).

## Related and license

Analysis is built on `go/types` and [golang.org/x/tools/go/ssa](https://pkg.go.dev/golang.org/x/tools/go/ssa).

Part of the [Pfau Labs linters](https://github.com/orgs/PfauLabs/repositories?q=topic:deslop) alongside [`korsai`](https://github.com/PfauLabs/korsai) (Rust), [`tsuka`](https://github.com/PfauLabs/tsuka) (TypeScript), [`kotachi`](https://github.com/PfauLabs/kotachi) (Kotlin), and [`jakiri`](https://github.com/PfauLabs/jakiri) (Java). Contributing guidelines live in [`AGENTS.md`](AGENTS.md). Licensed under [MIT](LICENSE).
