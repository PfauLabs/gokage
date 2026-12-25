# AGENTS.md

Guidance for coding agents working in `gokage` (`PfauLabs/gokage`), a deterministic linter that looks at a whole Go module or workspace at once.

## Architecture

1. **Load** (`internal/load`): asks `go list` for the packages, answers from the cache what has not changed, and type-checks the rest from source.
2. **Extract** (`internal/extract`): turns one type-checked package into facts (`internal/facts`), which are cached per package.
3. **Link** (`internal/program`): joins the facts of all packages into symbols, references and a call graph, and decides what is public API.
4. **Check** (`internal/rules`): the rules. `internal/check` puts the phases together.

Only `internal/load`, `internal/extract` and `internal/fix` may import `go/ast`, `go/types` or `golang.org/x/tools`. A rule that needs more gets a new fact. `docs/design.md` has the reasons and the measurements, `docs/plan.md` the rules to come.

## Rules for the code

- **Raise `facts.Version`** with every change to a type in `internal/facts`, to what a fact means or to how it is extracted. Cache entries do not describe their types, and old ones would give wrong findings.
- **Same input, same bytes.** Sort whatever comes from a map before it is written or reported.
- **Merge.** Facts about test files come from a check of their own at times. A new kind of fact with keys or indexes needs its lines in `internal/facts/merge.go`.
- **Library knowledge goes into `models/*.toml`**, not into the rules.
- **Never write into the checked project.** Only `gokage fix` may, and only after the result has been built.

## Changing a rule

- A false finding on ordinary code is a bug. Fix the cause and add a fixture.
- `internal/fixtures/testdata/<rule>/reported` holds findings next to the closest code that must stay silent. `variants/*.edit` changes a few lines, and each must change a finding.
- `just bless` rewrites the expected files. Read the diff: it is the review of the change.
- Compare the findings on the corpus before and after (`scripts/corpus`), and read each one that changed.
- A new rule starts as `experimental`. It moves to `slop` or `architecture` when the labels in `scripts/corpus` have the evidence; a test enforces this.
- Every rule has a page in `docs/rules/` and a row in `docs/rules.md`. The page says what the rule misses.

## Verification

```bash
just check
```

It runs what CI runs, and ends with gokage checking itself with every rule.

## Changelog and releases

Record what users notice in `CHANGELOG.md` under `## [Unreleased]`. Never edit a version, cut a heading or push a tag: the Release workflow does that, see `docs/releasing.md`.
