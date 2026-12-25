# `stdlib-reimplementation`

**Profile:** architecture · **Severity:** warning · **Category:** Copies

Reports helper functions that do what a function of the standard library does, and loops that collect the keys of a map to sort them. Readers know `slices.Contains`. They have to look up `contains` to be sure.

## What it catches

A function whose whole body is a known way to write one of these, if the Go version of the file has it:

`slices.Contains`, `ContainsFunc`, `Index`, `IndexFunc`, `Equal`, `Max`, `Min`, `Reverse`, `Clone` and `Sorted`, `maps.Keys`, `Values`, `Clone`, `Copy` and `Equal`, `strings.Contains`, `ContainsFunc`, `ContainsRune`, `ContainsAny`, `Index`, `IndexByte`, `HasPrefix`, `HasSuffix`, `TrimPrefix`, `TrimSuffix`, `CutPrefix`, `CutSuffix` and `Join`, `strconv.Itoa`, `cmp.Or` and `Compare`, `math.Abs`, and the builtins `min`, `max` and `clear`.

Where the known code has a parameter, the helper may have a constant, a variable of the package, a field or a short expression: a function that looks for a day in the list `openDays` is found as well.

In longer functions one piece of code is known: three statements that declare a list, put the keys of a map into it, and sort it. That is `slices.Sorted(maps.Keys(m))`.

The version is that of the `go` line in `go.mod`, or of a `//go:build` line in the file. The names of parameters and variables do not count, nor does the order of `a == b`. The bodies are in [`models/stdlib.toml`](../../models/stdlib.toml). A test runs each of them beside the call, with nil, empty and other values.

## Example

```go
func contains(list []string, name string) bool {
	for _, have := range list {
		if have == name {
			return true
		}
	}
	return false
}
```

```text
warning[stdlib-reimplementation]: `internal/stock.contains` does what `slices.Contains(list, name)` does
  --> internal/stock/stock.go:37:6
   |
37 | func contains(list []string, name string) bool {
   |      ^^^^^^^^
   = evidence: the code is written for Go 1.22, and `slices.Contains` exists since Go 1.21
   = fix: delete `internal/stock.contains` and use `slices.Contains(list, name)` instead
   = legit if: the helper has to stay, for example because it is about to do more; then add `//gokage:ignore stdlib-reimplementation <reason>`
```

## How to fix

If callers can write the call themselves, delete the helper and use the call with the arguments of the helper. If the helper knows something that they do not, such as the list `openDays`, keep it with its name, and write the call as its body. The finding says which of the two it is. Where the result can differ, the finding says how. The usual case is a list that is empty: the helper gives an empty slice and the standard library nil. Both have the length 0, but JSON has `[]` for one and `null` for the other.

## What is left alone and limits

- **Copies.** If [`duplicate-body`](duplicate-body.md) reports a helper, this rule is silent about it, so that no function gets two findings. That holds also when `duplicate-body` does not run. Fix the copies first; the one that is left gets a finding here.
- **Floats.** `min` and `max` treat NaN and the two zeros in their own way, so helpers for floats are not reported. Neither are helpers for them with a type parameter, which may be used with floats, nor those with a type of the project.
- **Arguments that may fail or do something.** A call computes all its arguments, and the code maybe not. So the rule is silent if one of them reads an element, divides, reads a field through a pointer that may be nil, or calls a function that does more than compute.
- **Short code that is as clear as the call.** `cmp.Or`, `cmp.Compare`, `min`, `max`, `clear`, `math.Abs`, and copies such as `slices.Clone`, `slices.Collect` and `maps.Copy` are reported only if the helper can go. For another body alone they gain too little: a judge found 4 of 28 such findings worth it.
- **Dead helpers** belong to [`unwired-code`](unwired-code.md).
- **Helpers that have to stay** keep their name and get another body only: methods, exported functions of public packages, those with a doc comment of two lines or more, which says why they exist, and a helper like `min` that is passed to a function, because a builtin is no value. If such a helper is a single `return` already, there is no finding.
- **Helpers whose doc comment names the function** of the standard library. The author knows it.
- Files that only some build configurations include, tests, generated files and [code of others](../rules.md#files-without-findings).
- **Other ways to write the same.** Only the listed bodies are known. Apart from sorted keys, a loop inside a longer function is not reported; `modernize` finds some of these. Keys that pass a condition first, or that are sorted later, are not found either.
- **Copies of a map without a check for nil.** `maps.Clone` gives nil for nil, and writing to that panics.
- **Clamping** a number between two others is not known: for a lower limit above the upper one, no combination of `min` and `max` does what the usual helper does.

## When the finding is wrong

The helper or its body has to stay, for example because it is about to do more:

```go
//gokage:ignore stdlib-reimplementation <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file stdlib-reimplementation <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
