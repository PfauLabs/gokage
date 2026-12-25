# `write-only-field`

**Profile:** architecture · **Severity:** warning · **Category:** Dead & hollow layers

Reports struct fields that the code sets and never reads, or never touches at all. Somebody computes the value, passes it around and keeps it up to date, and nothing depends on it. Sometimes it is a bug: an option that has no effect.

## What it catches

A field is reported when production code sets it and no code reads it, tests included. Setting means an assignment, a value in a struct literal, `x.n++`, and `x.list = append(x.list, v)`.

A field that no code sets either is reported as never used.

Exported fields count too, if the package is not public API. If nothing reads a field that holds a struct, the fields of that struct are not reported one by one.

## Example

```go
type Server struct {
	name    string
	retries int       // set and never read
```

```text
warning[write-only-field]: field `internal/server.Server.retries` is set but never read
  --> internal/server/server.go:19:2
   |
19 |     retries int       // set and never read
   |     ^^^^^^^
   = evidence: set at internal/server/server.go:46:27
   = evidence: no code reads it, tests included
   = fix: delete `internal/server.Server.retries` with the code that only computes its value; or read it where the value matters
   = legit if: something reads `internal/server.Server.retries` by reflection, or it keeps a value alive; then add `//gokage:ignore write-only-field <reason>`
```

## How to fix

Delete the field with the code that only computes its value. Or read it where the value matters.

## What is left alone and limits

- **Types that are compared**, used as map keys, converted to another struct type or passed through `unsafe.Pointer`: every field counts as read. So does a struct that becomes an `any` by value, since an `any` can be compared or printed. The same goes for the structs it holds, but not for those behind a pointer.
- **Exported fields of a type that becomes an `any` through a pointer**, or through an interface that does. Something may print or encode them.
- What only carries a value does not count: functions such as `(*sync.Pool).Put`, what a test prints when it fails, and the messages of Bubble Tea, which go to a type switch of the project. They are in [`models/values.toml`](../../models/values.toml). A message that the project prints as a whole looks unread.
- **Maps and slices that get entries**, as in `x.seen[k] = true`. Other code may hold the same map.
- **Fields with a tag.** Settings that nothing reads belong to [`inert-config-field`](inert-config-field.md).
- **Exported fields of results.** If an exported function of a package that others could import returns the struct, the field may be for them.
- **Planned code.** The comment of the field or of its type says "TODO: use", "currently unused" or the like.
- **Embedded fields**, `noCopy`, and types whose name says mock, fake, stub, dummy, noop or spy.
- **Structs without a name** that the package writes down twice. The values may go from one to the other.
- A field that is only read to compute its own next value, as in `x.n = x.n + 1`, counts as read.
- **Public API**: exported names of packages that other modules can import, see [`[api] public`](../configuration.md#public-api).
- **Names in templates**, for exported fields, and in files of other build configurations that can see the type: a name that occurs there may have more users.
- **Generated files and [code of others](../rules.md#files-without-findings)**, and files for some systems only.

## When the finding is wrong

Something reads the field by reflection, or it keeps a value alive that the garbage collector must not take. Say so:

```go
//gokage:ignore write-only-field <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file write-only-field <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
