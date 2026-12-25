# `unused-interface-method`

**Profile:** architecture · **Severity:** warning · **Category:** Needless abstractions

Reports methods of interfaces that nobody calls through the interface. Every type behind the interface and every test double has to have them for nothing.

## What it catches

A method is reported when no code calls it on a value of the interface, tests included. Calls on the types themselves do not count, because they work without the interface.

Neither do wrappers. If the only caller is a method of the same name in another implementation, as in `func (l *logged) Peek() { return l.inner.Peek() }`, and nobody calls that one, the whole chain exists for the interface.

One interface gives one finding.

## Example

```go
type Queue interface {
	Push(job string) error
	Pop() (string, error)
	// Clear is called by nobody.
	Clear() error
	// Peek is called only by Logged, which has it because of the interface.
	Peek() (string, bool)
```

```text
warning[unused-interface-method]: nobody calls `Clear`, `Peek` through the interface `internal/queue.Queue`
  --> internal/queue/queue.go:16:2
   |
16 |     Clear() error
   |     ^^^^^
   = evidence: the interface has 7 methods, and no code calls these on a value of it, tests included; methods of the same name that pass a call on do not count
   = evidence: types that have to implement them: `internal/queue.File`, `internal/queue.Memory`, `internal/queue.logged`
   = evidence: code calls `internal/queue.Memory.Clear` without the interface, so that stays
   = fix: delete `Clear`, `Peek` from `internal/queue.Queue`, and from the types where nothing else uses them
   = legit if: a caller of `Clear`, `Peek` is about to come; then add `//gokage:ignore unused-interface-method <reason>`
```

## How to fix

Delete the method from the interface. Then delete it from the types where nothing else uses it: [`unwired-code`](unwired-code.md) finds those once the interface is smaller.

## What is left alone and limits

- **Methods that another interface asks for.** If a value of the interface is used as a second one, by assignment, as an argument, as a type argument or in a struct that embeds it, the methods of the second have to stay.
- **Methods of libraries.** `Close() error` or `Unwrap() error` in an interface says what its values can be taken for. A method counts as such if an interface of the standard library or a dependency has one with its name and number of parameters and results. That hides some real findings.
- **Interfaces that code asks for** with `x.(I)` or in a type switch. Each method may be there to tell types apart.
- **Marks** such as `isNode()`, whose implementations have no code, and methods such as `CanOwn() bool` that say `true` for most types.
- **Methods that all types have from one embedded type**, if that type needs the method itself.
- **Planned code.** The comment of the method says "TODO: use" or "unused for now".
- **Interfaces inside public structs.** The struct has the methods, and other modules may call them.
- **Interfaces with one implementation**, which [`single-impl-interface`](single-impl-interface.md) reports as a whole.
- **Interfaces without any call.** Their values go somewhere that gokage does not follow.
- Calls by reflection, as `net/rpc` makes them, are not seen.
- **Public API**: exported names of packages that other modules can import, see [`[api] public`](../configuration.md#public-api).
- **Names in templates** and in files of other build configurations: a name that occurs there may have more users.
- **Generated files and [code of others](../rules.md#files-without-findings)**, and files for some systems only.

## When the finding is wrong

A caller is about to come, or the method is called by reflection. Say so:

```go
//gokage:ignore unused-interface-method <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file unused-interface-method <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
