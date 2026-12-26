# `unset-field`

**Profile:** experimental · **Severity:** warning · **Category:** Dead & hollow layers

Reports struct fields that the code reads and that nothing ever sets, tests included. Such a field holds its zero value for good. A filter never filters, a hook is never called, and an error message ends with `<nil>`. Often the code that should set the field was forgotten.

## What it catches

A field is reported when production code reads it, compares it or calls it, and no code gives it a value: no assignment, no struct literal, no address of it that somebody could write through.

If nothing sets any field of a struct, that is one finding for the struct.

## Example

```go
type Options struct {
	City     string
	MinPrice int
}
```

```text
warning[unset-field]: field `internal/hotels.Options.MinPrice` is read, but nothing ever sets it
  --> internal/hotels/hotels.go:14:2
   |
14 |     MinPrice int
   |     ^^^^^^^^
   = evidence: read at internal/hotels/hotels.go:43:8, internal/hotels/hotels.go:43:30
   = evidence: no code gives it a value, tests included, so it is always the zero value
   = fix: set `internal/hotels.Options.MinPrice` where the struct is made; or delete it with the code that depends on it
   = legit if: something sets `internal/hotels.Options.MinPrice` by reflection, or the code that sets it is about to come; then add `//gokage:ignore unset-field <reason>`
```

## How to fix

Look at the code that reads the field first. If it does something people rely on, set the field where the struct is made. If nobody misses it, delete the field together with that code.

## What is left alone and limits

- **Fields that a test sets.** They are there so that a test can change something.
- **Fields with a tag**, and all fields of a struct that has one with a tag or embeds a type of a library. A decoder or a container such as `fx.In` may fill them.
- **Types that something else can fill:** a pointer to one goes to a function that takes `any`, it is a type argument, it is converted from another struct, or it is compared as a whole.
- **Structs and arrays inside of a struct.** Their parts may be set one by one. gokage looks at the fields of the inner struct instead, if it belongs to the project.
- **Fields that only a getter gives out,** and those that are only copied into a field that other code sets as well.
- **Types with type parameters** and structs without a name.
- **Public API**: exported names of packages that other modules can import, see [`[api] public`](../configuration.md#public-api).
- **Types that no production code reaches.** [`unwired-code`](unwired-code.md) has those.
- **Generated files and [code of others](../rules.md#files-without-findings)**, and files for some systems only.

Settings that a file or a flag fills and nobody reads are the opposite case, see [`inert-config-field`](inert-config-field.md) and [`write-only-field`](write-only-field.md).

## When the finding is wrong

Something sets the field by reflection or from assembly. Say so:

```go
//gokage:ignore unset-field <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file unset-field <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
