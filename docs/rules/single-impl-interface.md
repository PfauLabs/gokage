# `single-impl-interface`

**Profile:** experimental · **Severity:** warning · **Category:** Dead & hollow layers

Reports interfaces that one type implements and that no test replaces. Whoever reads the code has to look up what stands behind the interface, and every change of a method has to be made twice.

## What it catches

An interface of the project is reported when all of this is true:

- One type implements it, tests included.
- A value of that type is used as the interface somewhere.
- The interface and the type are in the same package.
- The code that uses the interface can name the type: the type is exported, or nothing outside its package uses the interface.

## Example

```go
// Storage was made for a second storage that never came.
type Storage interface {
	Put(name string, width int) error
	Has(name string) bool
}
```

```text
warning[single-impl-interface]: interface `internal/store.Storage` has one implementation and no test double
  --> internal/store/store.go:7:6
   |
 7 | type Storage interface {
   |      ^^^^^^^
   = evidence: internal/store/store.go:13:6: `internal/store.Disk` is the only type that implements it, tests included
   = evidence: a change of 2 methods has to be made in both places
   = fix: use `*internal/store.Disk` where `internal/store.Storage` is used now, and delete the interface
   = legit if: a second implementation or a test double is about to come; then add `//gokage:ignore single-impl-interface <reason>`
```

## How to fix

Use the type in the places that name the interface, and delete the interface. When a second implementation comes, the interface is quickly written again.

## What is left alone and limits

- Interfaces with a test double: a second type in a test file, or an only type whose name says mock, fake, stub, dummy, noop or spy.
- Interfaces in another package than the type. They keep the two packages apart, which is what many Go programs use them for.
- Interfaces whose comment says that another implementation is planned: "a future socket-based source", "a network source will implement it", "later cloud adapters". The same goes for a comment that says why it is an interface, or that this is the only implementation.
- Interfaces that show less than a sixth of the exported methods of an exported type. They keep whoever gets one from the rest.
- Unexported interfaces with one method, if the type has three exported ones or more. They say what one user needs of it.
- Interfaces that a function type implements, as `http.HandlerFunc` does. Every function can be one.
- Interfaces that a struct embeds to have their methods.
- A custom of the project: at least five interfaces share the last word of their names, such as `Service` or `Provider`, and one of them has several implementations or a test double.
- Kinds of the same thing: an interface that extends one of the public API or one with at least three implementations, or that stands in a file with five others that have more than one.
- An interface that shows other packages an unexported type is reported. Judges found most of these worth a change, but it is a matter of taste: about one in five was not.
- Interfaces whose type is in a file for some systems only, or whose methods all appear in files that this run does not check.
- Interfaces with an `Error` method. A nil pointer in an error is not nil, so a type cannot take their place.
- Interfaces that code asks for with `x.(I)` or in a type switch.
- Code below `example` or `examples`.
- Interfaces that are the elements of a slice, a map or a channel, as in `[]Check` or `map[string]Codec`, or that the functions in a map with names return, as in `map[string]func() Codec`. Such a list has room for more.
- Interfaces whose only type is generic. It is one type for each argument.
- Interfaces that another interface embeds, that a type of the standard library or a dependency is used as, that have type parameters or list types, and those without methods of their own.
- Public API of a library, also under another name as in `type Context = internal.Context`, see [`[api] public`](../configuration.md#public-api).
- Generated interfaces, interfaces whose only type is generated, and [code of others](../rules.md#files-without-findings).
- gokage counts every type of the project that has the methods, used as the interface or not. Two types that share a method such as `Name() string` by chance hide the finding.
- A second implementation in another repository is not seen.

## When the finding is wrong

A second implementation or a test double is about to come, or one exists where gokage does not look:

```go
//gokage:ignore single-impl-interface <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file single-impl-interface <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
