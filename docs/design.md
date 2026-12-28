# gokage design

Status: stage 0 result, 2026-12-25, revised after two independent reviews (Gemini Neon and Claude; both chose Go before they saw this page). The code now follows it; where it chose another way, the text says so. The rules are in [plan.md](plan.md).

gokage is a deterministic linter for Go that looks at a whole module or workspace at once. This page records how it will load and analyze code, what was measured to decide that, and what was rejected.

Claims are marked **[measured]** (a probe or a timed run), **[read]** (Go or tool source) or **[open]** (not verified yet).

## Decisions

| Question | Decision |
|---|---|
| Language | Go only, one binary |
| Front end | `go/parser` and `go/types` from the standard library |
| Loading | Our own loader over `go list`, whose answer is cached. The module is checked from source; dependencies too, without function bodies |
| Phases | 1: extract facts per package. 2: merge them and run the rules. Only facts cross the border |
| Cache | One facts file per package in the user cache directory, keyed by its content and the declarations it imports |
| Tests against production | By file name (`_test.go`), not by comparing builds |
| Symbol identity | Name keys, `pkgpath.(Recv).Name` |
| Data flow | SSA per package during extraction, dropped afterwards |
| Call graph | Linked in phase 2 from facts: static calls, interface calls and function values |
| Incomplete input | Exit 2 and no findings |
| `golangci-lint` plugin | Not possible |

## Why Go and not Rust

The owner would have liked Rust if it made the tool faster and leaner. Two Rust ports of the Go type checker exist, both weeks old and each by one author:

| | Licence | Findings |
|---|---|---|
| [guff](https://github.com/dakimura/guff) | GPL-3.0 | Ports `types2`, SSA, the export data reader, `go list` and most of golangci-lint. Cannot be linked into an MIT tool |
| [dyigo](https://github.com/ryogrid/dyigo) | BSD | A Go compiler. Its checker gave 0 differences from `go/types` on 902,000 definitions and uses in cli, crush and prometheus **[measured]**. Single-threaded, no export data reader |

So Rust is possible. It does not pay:

- **The checker is not faster in practice.** Checking `cli` with all dependencies: dyigo 3.3 s, `go/types` 4.6 s on one thread and 2.2 s on eight. `prometheus`: 13.0, 12.1 and 6.8 s **[measured on a busy machine]**.
- **The whole tool is not faster.** guff is quick on a repeated run because it does not call `go list`. With the answer of `go list` cached, the Go prototype does the same:

| `crush` / `cli`, best of three | guff | Go prototype |
|---|---:|---:|
| Nothing changed | 0.05 / 0.24 s | 0.07 / 0.11 s |
| Leaf file edited | 0.27 / 0.90 s | 0.22 / 0.23 s |
| Core file edited | 0.83 / 0.89 s | 0.39 / 0.35 s |
| Peak RSS after an edit | 919 / 802 MB | 454 / 205 MB |

  The two do different work (guff runs five linters, the prototype extracts facts), so this shows only that Go is not the bottleneck **[measured]**.
- **A port has to follow every Go release.** `go/types` comes with the toolchain.
- **`go install` and `go tool` would be lost.**

A Go extractor with rules in Rust was rejected too: about half of `korsai` is its driver (34.8k of 68k lines), and that half would be in Go anyway.

The border between the phases stays strict, so phase 2 could move if it ever hits a measured limit.

## Loading

### What was compared

Five prototypes share one fact extractor: declarations, 219k resolved references for `crush`, normalized body hashes.

| | Loader |
|---|---|
| `a` | `go/packages`, module from source, dependencies from export data |
| `b` | `go vet -json -vettool`: Go runs our binary once per package |
| `c` | `go list -export -deps -test`, each package checked alone against export data, own cache |
| `d` | `go/packages`, everything from source |
| `e` | `go list -deps -test`, module checked from source in import order, export data only for what is outside the module, own cache |

`a`, `b`, `c` and `e` produced identical facts on `go-toml`, `cli` and `crush`, and `a` and `e` also on cobra, caddy, etcd, hugo, prometheus, tailscale, golang/tools and beads **[measured]**. On kubernetes 14 of 1.25 million facts differ, and there `e` is right: see "Interface methods" under traps.

### Timings

Apple Silicon, 18 cores, 48 GB, Go 1.27.5, `GOMAXPROCS=8`. The machine was busy with other work (load average 70–190), so wall times are pessimistic; the table gives the best of three runs, except the cold runs, which ran once. CPU time includes the `go` command and the compiler. RSS is gokage's own process; the compilers that `a`, `b` and `c` start take up to 2.3 GB more on a cold run. These numbers are from before the list cache, so `e` is faster now.

`crush` (1,538 Go files, 111 units):

| Situation | | a | b | c | **e** |
|---|---|---:|---:|---:|---:|
| Empty build cache | wall | 56 s | 46 s | 48 s | **38 s** |
| | CPU | 361 s | 306 s | 354 s | **250 s** |
| Dependencies built, no facts | wall | 2.1 s | 6.9 s | 11.6 s | **1.1 s** |
| Nothing changed | wall | as above | 1.8 s | 1.0 s | **0.5 s** |
| One leaf file edited | wall | 2.8 s | 2.4 s | 1.5 s | **1.0 s** |
| One core file edited | wall | 12.0 s | 10.6 s | 11.9 s | **1.2 s** |
| | CPU | 86 s | 44 s | 86 s | **4.9 s** |
| Peak RSS | | 760 MB | 66 MB | 624 MB | **484 MB** |

`go-toml` (74 Go files): nothing changed 0.14 s with `e`, 0.25 s with `b`, 0.32 s with `c`; empty build cache 6–7 s with each.

`kubernetes` (18,390 Go files, 1,527 units, 1.17 million references). Best of two runs, the first two columns ran once:

| | Empty build cache | CPU | Dependencies built, no facts | Nothing changed | Leaf file edited | Core file edited | Peak RSS |
|---|---:|---:|---:|---:|---:|---:|---:|
| a | – | – | 11.2 s | as before | – | – | 3.7 GB |
| b | – | – | – | 5.9 s | – | – | 0.3 GB |
| c | 147 s | 1,564 s | 71.6 s | 5.2 s | 6.8 s | 66.3 s | 1.8 GB |
| **e** | **25 s** | **161 s** | **5.0 s** | **3.0 s** | **4.1 s** | **4.8 s** | 1.2 GB |

A dash means not measured. `a` profits here from compiled packages that `c` had left in the build cache; without them it took 74 s.

The case that matters most is the edit loop of a coding agent, and there `e` is the fastest by a wide margin after a change to a widely used package. The others make the `go` command compile every package that depends on the edited one before they can start. `e` never compiles the module.

### How it works

1. **List.** `go list -deps -test -json` describes every package without compiling. Its answer is cached under a hash of the module files, the names of all files, and each Go file up to the end of its imports. An edit inside a function does not change that hash, so `go list` does not run. This takes `crush` from 0.8 s to 0.07 s when nothing changed **[measured]**. An index in the cache keeps the hashes of each file with its size and the times of its last change, as `git` does, so only files that changed are opened.
2. **Key.** See below. Packages whose key is in the cache are done; if all are, nothing is type-checked.
3. **Dependencies.** From source without function bodies. A small scanner blanks the bodies before the parser sees them, and imports that only bodies need are not followed. Export data gives the same facts on `crush`, and with an empty build cache source is far cheaper: 2.8 s and 9 s of CPU against 21.6 s and 184 s **[measured]**. With a warm cache export data would save about 0.4 s and 200 MB; one way of loading is worth more than that, and the traps of export data below go away.
4. **A dependency that imports the module** works for the same reason. Its export data would bring a second copy of the module's types, and valid code fails: `opentelemetry-go` builds, and the first prototype rejected it with type errors. From source there are none **[measured]**.
5. **The module** is checked in import order, in parallel: once without bodies for its importers, and once with bodies and in-package tests for the facts. Syntax trees and SSA are dropped as soon as the facts are out.

### Cache keys

The first version of this page hashed sources, imports and "path and version" of dependencies. That is wrong, and both reviewers showed stale results. A key has to cover:

- the versions of gokage's facts, of its models and of Go (`GOVERSION`);
- `GOOS`, `GOARCH`, `CGO_ENABLED`, `GOEXPERIMENT`, build tags, and the language version of the module;
- the sources, embedded files and cgo inputs of the package;
- everything it imports, dependencies included, so that a changed indirect dependency counts: their sources without the function bodies;
- the content of a dependency that is replaced by a local directory or vendored.

If a file is saved between hashing and parsing, the run notices and stores nothing it extracts from then on. Entries are written to a temporary file and renamed, and old ones are removed by size and age.

An edit inside a function re-extracts one package, however many import it. In Prometheus that takes 0.17 s after an edit in `model/labels`, where re-extracting all importers took 1.5 s **[measured]**. An edit to a declaration, or to a comment outside of the bodies, still re-extracts them. Files edited at random in seven projects, 48 rounds in all, gave the same report with a warm cache as with an empty one **[measured]**.

Known limit: the index trusts size and dates. On macOS and Linux the date of the last status change is one of them, and programs cannot set it. On Windows a file that was replaced by one of the same size and the same modification date goes unnoticed.

### Rejected

- **`go vet -vettool`.** Since Go 1.26 the `go` command caches the tool's standard output and replays it, so facts can be collected without touching cache internals **[read, measured]**. It is the closest thing to korsai's `RUSTC_WORKSPACE_WRAPPER`, and it needs the least memory. It loses because Go compiles the module first and starts one process per dependency (Go 1.24 and 1.25 do not cache the output at all), and because a lost cache entry drops a package silently **[measured by a sub-agent]**. It remains the way to support other build systems later.
- **`go/packages`.** Compiles the module too, keeps everything in memory, has no cache of results.
- **Everything from source with bodies (`d`).** About 3 GB for `crush` **[measured]**. Without bodies it is cheap, see above.
- **A `golangci-lint` plugin.** Plugins are `go/analysis` analyzers that see one package at a time, facts flow only from a dependency to its users, packages found in the cache are skipped, and there is no hook for the end of a run **[read]**. "Who uses this?" has no answer there.

## Facts

- Extraction may import `go/ast`, `go/types` and friends. Everything after it may not. A test checks the imports.
- `facts.Version` goes into every cache key. Any change to the meaning of a fact raises it.
- A facts file holds paths relative to the module root, so two checkouts share the cache.
- The rules about documentation and comments look for names in every file of the project. That answer is cached under the names and the size and times of all files. A file that changed in the last two seconds, or an overlay, turns this off.
- Prefer general facts (declarations, references with access kind, conversions to interfaces, flow of functions and types, calls with the origin of their arguments and the fate of their results, a normalized body tree) over one fact per rule. korsai's wire format grew a struct for nearly every rule.
- Sort everything before it is written or reported. Tests compare the output of several runs with different `GOMAXPROCS`.

### Symbol keys

`go list` gives a package as `p`, `p [p.test]`, `p_test [p.test]` and `p.test`, and `types.Object` differs between them. Keys are names: `example.com/m/p.(T).Get`, after `Origin()` for generics and without `*`.

- On `golang/tools`, 12,226 such keys matched 12,226 declaration positions **[measured by a sub-agent]**.
- `objectpath` refuses unexported package-level names, and encodes methods by index, so adding a method would break baselines.
- Positions are unusable: export data has no real columns, and `//line` and cgo shift files.
- `init` and `_` can repeat in a package and get the file name and an ordinal. Fields use the path through the type. Locals never leave their function.

### Tests

The compiler accepts test code only from `_test.go` files, so one check of `p` with its tests covers both, and the file name tells them apart. korsai has to compare two builds for this. Packages that exist for tests (`testutil`, helpers that take `*testing.T`) are recognized by who imports them, as in `kotachi`.

## Analysis

### Calls and data flow

"Reach" is the number of functions from which `exec.Cmd.Run` seems reachable **[measured]**:

| | crush reach | callees per dynamic call, p50 / p90 / max | cli reach | callees, p50 / p90 / max |
|---|---:|---|---:|---|
| static calls only | 2 of 7,026 | – | 35 of 4,344 | – |
| VTA | 10 of 7,028 | 1 / 4 / 56 | 102 of 4,292 | 2 / 3 / 220 |
| VTA without function values | 2 of 7,028 | – | – | – |
| RTA | not run | – | 525 of 3,775 | 4 / 21 / 362 |
| CHA | 1,575 of 7,028 | 3 / 1,115 / 1,115 | 555 of 4,292 | 4 / 21 / 811 |

- CHA and RTA connect nearly everything with everything. Rules cannot rest on them.
- VTA is good and not as expensive as this page first said: 3 GB was the price of loading the sources of all dependencies. With export data SSA and VTA over `crush` take 0.9 s and 506 MB **[measured]**. It still needs the whole module in memory on every run, so it cannot be cached per package.
- Function values matter: without them 8 of the 10 paths to `exec.Cmd.Run` in `crush` disappear.

So extraction builds SSA per package and writes down where functions and concrete types flow: into parameters, fields, package variables, results and interfaces. Closures are nodes of their own. Phase 2 links these edges. VTA from `x/tools` serves as the oracle in tests: our graph is compared with it on the corpus.

SSA already serves wave 1, where it shows which types become interface values. It comes from `golang.org/x/tools`, pinned to an exact version. A dynamic call with more than eight possible targets counts as unknown.

### What the design cannot do

- `lock-order-cycle`: two locks of the same field in different instances look the same.
- `needless-copy`: needs to know who changes or keeps both values across calls.
- `panic-reachable-from-exported`: index bounds are out; assertions, nil maps and `Must*` are possible.

A table of every rule and the facts it needs comes first in stage 1.

### Liveness

Direct references are not enough: in `cli`, 365 exported methods have no visible use, and 13 are left after interfaces are taken into account **[measured by a sub-agent]**. A method is alive if

1. something other than its own type uses it;
2. its type is converted to an interface that has the method;
3. its type is reachable from a converted type (fields, elements, pointers) and implements a visible interface;
4. it is `Is`, `As` or `Unwrap` of an error type;
5. its type is reachable as in 3 and the method matches an interface found in the source of a dependency. Export data hides unexported interfaces.

In 2, 3 and 5 the type must have the other methods of the interface as well. One method of `sort.Interface` alone is of no use to anybody.

Generated files count as users and get no findings. `//go:linkname` and `//export` keep a symbol alive, and so do names in templates, in `.s` files and in Go files that the build leaves out, if the file can see the symbol: it is in the same package or imports it. Without regard to that, the names hid 631 dead symbols and 228 write-only fields on the corpus; of 18 such fields in a sample 17 were real **[measured]**. The precision of this rule is not labelled yet **[open]**.

This is where gokage adds something over `deadcode`, which treats every exported method of a type that reaches an interface as alive, and over `staticcheck`, which gives up on exported names.

### Public API

Go has no `publish = false`. Exported names are left alone in every package that another module can import, and a note says how many of them have no use here. `[api] public` in the configuration changes that, and workspace siblings always count as users.

Until the fourth set of held-out projects gokage made a guess: a module whose own binaries reach at least 85% of its public packages was an application, and its exported names were checked, too. The guess failed for step-ca, spirit and nats-server, which others import although they are programs first. Over all labels 45 of 60 findings that rested on it were right, on the fourth set 2 of 12, and `gokage fix` would have deleted the API of these projects **[measured]**. Tags, README and pkg.go.dev do not tell applications from libraries either **[measured by a sub-agent]**.

### Compiler diagnostics

`-gcflags=-json=0,<dir>` reports escapes, inlining and, usefully, the bounds and nil checks the compiler could not remove **[measured]**. The files are side effects that the build cache does not restore, so the module would be recompiled each time. Not a source of facts for now; a candidate for experimental rules about copies and panics.

## Traps and answers

| Trap | Answer |
|---|---|
| A binary built with an older Go cannot read a newer toolchain's export data. Built with 1.26, it fails on `math/rand/v2` as soon as the `go` command is 1.27, whatever `go.mod` says **[measured]** | gokage reads no export data, but the older `go/types` does not know the newer language either. Compare `go env GOVERSION` with our own version first. Message with the versions and the way out, exit 2. A release for every new Go version. `go tool` always matches |
| In a workspace `go list` writes `go.work.sum` into the tree, even with `-mod=readonly` **[measured]** | Run with a copy of `go.work` in a temporary directory, with absolute paths in `use` and `replace`. This leaves the tree alone **[measured]**. A vendored workspace needs an overlay instead **[open]** |
| `GOFLAGS=-mod=mod` of the user changes `go.mod` | Always pass `-mod=readonly` or `-mod=vendor` |
| `go list ./...` drops directories whose files are all excluded by `GOOS` or tags, silently, with exit 0 **[measured]** | Walk the tree; scan excluded files for names and imports, and count as used what they can see |
| Nested modules are skipped silently | List them in a note; count their uses of our packages |
| cgo sources come rewritten and look generated | Decide from the original file |
| A method declared in a test file can shadow a promoted one, so production calls seem to go elsewhere **[measured by a sub-agent]** | If tests add a method to a type of the package, check it without tests too |
| Interface methods: for `type Derived Base`, export data says that `Derived` declares the methods, the source says `Base` **[measured]** | Checking the module from source avoids it inside a workspace. For interfaces of dependencies compare the method by name and signature, not by its key |
| `./...` covers one module of a workspace: 12 of etcd's units are in the root module, and it has 14 modules | Load every module of `go.work` (`go list work`) |
| A dependency that does not build can go unnoticed: `go/packages` reported no error for beads without its `gms_pure_go` tag **[measured]** | Our own type errors count, and the run ends with exit 2 |
| `go/types` accepts a few programs the compiler rejects | `fix` verifies with `go build` and `go vet` |

One run checks one configuration (`GOOS`, `GOARCH`, tags), and the output says which.

## Interface

CLI, JSON, SARIF, baseline and exit codes follow korsai: 0 clean, 1 findings, 2 the analysis failed. Differences:

**Suppressions** are `//gokage:ignore silent-error reason`. korsai's form, `// gokage-ignore[rule]: reason`, is an ordinary comment for Go: `go doc` would print it in the documentation of the symbol. The directive form is left out of it, and `gofmt` keeps it intact but moves it to the end of a doc comment **[measured]**. So it belongs to the declaration, not to the next line. Near misses such as `// gokage:ignore` are reported, since they would do nothing.

**Incomplete input.** If a package does not compile, gokage prints the errors, no findings, and exits 2, as `kotachi` and `jakiri` do. korsai reports a subset of rules.

**Experimental rules** run only when asked for. In `tsuka` they run by default, and a new rule breaks the CI of everybody who upgrades.

## Quality gates

- A rule leaves `experimental` at a precision of 0.80 or more on 30 or more labelled findings, some of them from held-out repositories. A test reads the labels and fails if a `slop` rule has no passing row. In the other linters nobody enforces the bar: a rule of `kotachi` with 98 of 98 on its own corpus got 0.78 on unseen code.
- Held-out repositories and the commit of gokage they were run with are recorded.
- Fixtures follow `tsuka`: a `reported` case with small `variants/*.edit`, where an edit that changes no finding fails the test.
- The corpus of stage 0 is 12 pinned repositories: cobra, go-toml, crush, cli, hugo, caddy, golang/tools, beads, prometheus, etcd, tailscale, kubernetes. All of them load; beads needs `-tags gms_pure_go`.

## Release

With `CGO_ENABLED=0` the prototype builds for Linux and macOS on both architectures from one machine, and the linker signs `darwin/arm64` ad hoc **[measured on macOS; from Linux open]**. No macOS runner is needed. The `go` directive of gokage stays as low as possible, because `go get -tool` raises the user's to match.
