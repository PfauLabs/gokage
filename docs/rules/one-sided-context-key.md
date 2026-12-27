# `one-sided-context-key`

**Profile:** experimental · **Severity:** warning · **Category:** Dead & hollow layers

Reports keys of a context of which the code uses one side only. It asks for `ctx.Value(streamKey)`, and no code ever puts a value there, so the answer is always nil and the branch behind it never runs. Or it puts a value there with `context.WithValue`, and no code ever asks for it.

The compiler cannot help here: a key is a value like any other, and the two sides mostly stand in different packages.

## What it catches

- **Asked for, never put there.** The middleware that did it is gone, or was never written. If only tests put the value there, the finding says so: the tests pass, and the program behaves in another way.
- **Put there, never asked for.** Each request pays for a value that nobody reads.

Keys are a constant of a type of the project, an empty struct such as `userKey{}`, or a package variable.

## Example

```go
type key string

const streamKey key = "stream"

func Answer(w http.ResponseWriter, r *http.Request) {
	if stream, _ := r.Context().Value(streamKey).(bool); stream {
```

```text
warning[one-sided-context-key]: code asks a context for `internal/desk.streamKey`, but nothing ever puts it there
  --> internal/desk/desk.go:17:2
   |
17 |     streamKey key = "stream"
   |     ^^^^^^^^^
   = evidence: asked for at internal/desk/desk.go:44:36
   = evidence: the answer is always nil
   = fix: put the value into the context with `internal/desk.streamKey` where it is known, or delete the code that asks for it
   = legit if: the code for the other side is about to come; then add `//gokage:ignore one-sided-context-key <reason>`
```

## How to fix

Look for the place that knows the value, mostly a middleware or the start of a request, and put it into the context there. If nobody has missed it, delete the key with the side that is left.

## What is left alone and limits

- **Keys of a type that is not of the project**, such as a plain string. Libraries may use the same one.
- **Keys that go anywhere else:** to a function, into a list, into a comparison in a `Value` method of the project. gokage does not follow them. This goes for all keys of a type if the code computes one of them, as in `context.WithValue(ctx, k, v)` with a parameter `k`.
- **Other stores of values**, such as `c.Set("user", u)` of gin or `Locals` of fiber.
- **Values that the code puts there and only tests ask for**, functions that only tests put there, and keys with a comment such as "lets tests reach a local server".
- **A comment** at the key that says that it is not used yet.
- **Public API**: exported keys of packages that other modules can import, see [`[api] public`](../configuration.md#public-api).
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).**

## When the finding is wrong

The code for the other side is about to come:

```go
//gokage:ignore one-sided-context-key <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file one-sided-context-key <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
