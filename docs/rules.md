# Rules

Every rule belongs to a profile, which says how far its findings can be trusted.

| Profile | Severity | Runs by default | What is in it |
|---|---|:---:|---|
| `slop` | error | yes | Rules that are nearly always right |
| `architecture` | warning | yes | Rules of taste that good code breaks at times |
| `experimental` | warning | no | Rules whose precision is not measured yet |

Experimental rules run when you name the profile or the rule:

```bash
gokage check . --profile experimental
gokage check . --only silent-error
```

A rule leaves `experimental` when at least 80% of 30 or more findings, judged one by one, are right. Some of the findings have to come from repositories that the rule was not tuned on. The rule then moves to `slop` or to `architecture`.

"Autofix" means that `gokage fix` can repair some of the findings by itself.

## Files without findings

These files get no findings from any rule. What they use still counts as used.

- **Generated files**, by the usual line `// Code generated ... DO NOT EDIT.`, by other words such as "Generated code, do not edit" above the package clause, or by `generated` in [gokage.toml](configuration.md).
- **Code of others.** The comments at the top of the file say that it was copied, forked or ported from a URL or a package path, or it carries the copyright of "The Go Authors" outside of golang.org. Or a `LICENSE` or `COPYING` file stands in its directory or one above, below the root of the module.
- **Excluded files**, by `exclude_paths` in gokage.toml.

Tests are read, but no rule judges them unless its page says so.

## `slop`

| Rule | Autofix | What it catches |
|---|:---:|---|
| [`unwired-code`](rules/unwired-code.md) | Yes | Production code that nothing reaches, or only tests do. |

## `architecture`

| Rule | Autofix | What it catches |
|---|:---:|---|
| [`silent-error`](rules/silent-error.md) | | Errors that are lost where the code does not show it, so that a result is wrong or data is gone. |
| [`stringly-matched-error`](rules/stringly-matched-error.md) | | Code that tells the project's own errors apart by their text. |
| [`log-and-return`](rules/log-and-return.md) | | Errors that a function logs and returns, and a caller logs again. |
| [`unchecked-status`](rules/unchecked-status.md) | | HTTP answers that the code saves or decodes without a look at the status. |
| [`answers-twice`](rules/answers-twice.md) | | HTTP handlers that go on after they have answered with a failure. |
| [`inert-config-field`](rules/inert-config-field.md) | | Settings and flags that the program accepts and nothing reads. |
| [`write-only-field`](rules/write-only-field.md) | | Struct fields that the code sets and never reads, or never uses. |
| [`unset-field`](rules/unset-field.md) | | Struct fields that the code reads and that nothing ever sets. |
| [`unfed-metric`](rules/unfed-metric.md) | | Metrics that the code registers and never updates. |
| [`dead-channel`](rules/dead-channel.md) | | Channels that the code waits for and nothing sends on or closes, and channels that nothing receives from. |
| [`unproduced-variant`](rules/unproduced-variant.md) | | Constants that the code checks for and that nothing ever produces. |
| [`unused-interface-method`](rules/unused-interface-method.md) | | Methods of interfaces that nobody calls through the interface. |
| [`invariant-argument`](rules/invariant-argument.md) | | Parameters that every call leaves empty or sets to the same bool. |
| [`forwarding-wrapper`](rules/forwarding-wrapper.md) | | Unexported functions that only call another function with the same parameters. |
| [`duplicate-body`](rules/duplicate-body.md) | | Functions with the same signature and body. |
| [`repeated-logic`](rules/repeated-logic.md) | | Functions that differ in a few places, and blocks of code that several functions repeat. |
| [`stdlib-reimplementation`](rules/stdlib-reimplementation.md) | | Helper functions that do what a function of the standard library does. |
| [`printed-pointer`](rules/printed-pointer.md) | | Pointers to a number, a text or a bool that are printed as an address. |
| [`untyped-json`](rules/untyped-json.md) | | Decoded data in a map[string]any that the code reads by three or more fixed keys. |
| [`assertless-test`](rules/assertless-test.md) | | Tests that can only fail by panicking. |
| [`mock-only-test`](rules/mock-only-test.md) | | Tests that never reach production code of the project. |

## `experimental`

| Rule | Autofix | What it catches |
|---|:---:|---|
| [`false-success`](rules/false-success.md) | | Code that drops the error of a write and then says that it has worked. |
| [`dropped-error`](rules/dropped-error.md) | | Errors that the code drops with `_ =` or `return nil` where it may matter. |
| [`error-source-erasure`](rules/error-source-erasure.md) | | Errors that are turned into text before the code that asks for them with errors.Is or errors.As, and questions for errors that nothing returns. |
| [`single-impl-interface`](rules/single-impl-interface.md) | | Internal interfaces with one implementation and no test double. |
| [`phantom-setting`](rules/phantom-setting.md) | | Flags in the documentation and variables in examples of an environment that no code knows. |
| [`incomplete-copy`](rules/incomplete-copy.md) | | Functions that copy or compare a struct field by field and leave one out. |
| [`never-registered`](rules/never-registered.md) | | Prometheus metrics that the code updates and never registers, and cobra commands that it sets up and never adds. |
| [`one-sided-context-key`](rules/one-sided-context-key.md) | | Values that the code asks a context for and nothing puts there, and values that it puts there and nothing asks for. |
| [`swapped-arguments`](rules/swapped-arguments.md) | | Two values of one type in each other's place, going by the names of arguments, fields and results. |
