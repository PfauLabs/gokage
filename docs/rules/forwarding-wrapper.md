# `forwarding-wrapper`

**Profile:** architecture · **Severity:** warning · **Category:** Needless abstractions

Reports unexported functions that do nothing but call another function with the same parameters, when not even the name says something new. There are two names for one thing, and a reader has to look at both to find out.

## What it catches

The body is one call. The arguments are the parameters, all of them and in their order, and both functions have the same types. The names consist of the same words, apart from the name of the package of the other function:

- `isHidden` calls `names.IsHidden`.
- `cleanPath` calls `paths.Clean`.
- `trimSpace` calls `strings.TrimSpace`.

## Example

```go
// cleanPath checks a path that the user gives.
func cleanPath(path string) (string, error) { return paths.Clean(path) }
```

```text
warning[forwarding-wrapper]: `main.cleanPath` does nothing but call `internal/paths.Clean`
  --> main.go:22:6
   |
22 | func cleanPath(path string) (string, error) { return paths.Clean(path) }
   |      ^^^^^^^^^
   = evidence: internal/paths/paths.go:11:6: `internal/paths.Clean` takes and returns the same
   = evidence: 1 call: main.go:13:23
   = fix: call `internal/paths.Clean` instead of `main.cleanPath`, and delete `main.cleanPath`
   = legit if: `main.cleanPath` is about to do more than `internal/paths.Clean`, or the callers must not depend on it; then add `//gokage:ignore forwarding-wrapper <reason>`
```

## How to fix

Call the other function and delete the wrapper.

## What is left alone and limits

- **Another name.** `userInput` calling `paths.Clean` says what the check is for.
- **A comment that names the other function**, or that says "wrapper", "delegates", "passthrough" and the like. Its author knows both. A comment that stands alone above several functions speaks for all functions of the file.
- **Exported functions.** They are the face that a package shows to others, even if they only pass a call on. Of 10 labelled findings about them 2 were worth a change, and 28 of 29 about unexported ones.
- **Wrappers around third-party libraries.** They keep the dependency in one place.
- **Methods that call a method of a field**, as in `s.cache.Get(name)`. The callers have no access to the field.
- **A function with one version for each system** behind the wrapper.
- **Functions that are values**, methods that an interface asks for, and generic functions.
- Wrappers that only tests call are left to [`unwired-code`](unwired-code.md).
- **Names in templates** and in files of other build configurations: a name that occurs there may have more users.
- **Generated files and [code of others](../rules.md#files-without-findings)**, and files for some systems only.

## When the finding is wrong

The wrapper is about to do more, or its callers must not depend on the other function. Say so:

```go
//gokage:ignore forwarding-wrapper <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file forwarding-wrapper <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
