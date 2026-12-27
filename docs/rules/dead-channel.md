# `dead-channel`

**Profile:** architecture · **Severity:** warning · **Category:** Dead & hollow layers

Reports channels in fields and package variables of which the code uses one side only. It waits for a channel that nothing closes or sends on, so a goroutine never stops. Or it sends on a channel that nothing receives from, and blocks for good once the buffer is full, at once if there is none.

The compiler and the usual linters see that the field is used and are content. It takes all packages of a project to know that the other side is missing.

## What it catches

- **Nobody to close it:** `case <-s.stop:` in a loop, and no `close(s.stop)` anywhere. The way out of the loop looks fine and does not exist.
- **Nobody to receive:** `w.reconnect <- true` in a function that was copied from a type where another goroutine reads the channel.
- **Never made:** the finding says so if nothing sets the channel either. To send on a nil channel or to receive from it blocks forever.

If only tests close the channel or send on it, the finding says so.

## Example

```go
type Pump struct {
	// stop is made and waited for. Close has forgotten it.
	stop chan struct{}
```

```text
warning[dead-channel]: code waits for the channel `internal/pump.Pump.stop`, but nothing sends on it or closes it
  --> internal/pump/pump.go:17:2
   |
17 |     stop chan struct{}
   |     ^^^^
   = evidence: it waits at internal/pump/pump.go:47:12
   = evidence: only tests do
   = fix: close `internal/pump.Pump.stop` or send on it where the thing happens that the code waits for, or delete it with that code
   = legit if: the code for the other side is about to come; then add `//gokage:ignore dead-channel <reason>`
```

## How to fix

Look for the place where the other side belongs: a method `Close` or `Stop`, or the goroutine that should read. If nobody needs the signal, delete the channel with the code that uses it.

## What is left alone and limits

- **Channels that go anywhere else**: to a function such as `signal.Notify`, out of a method, into another variable or into a struct with the same fields. gokage does not follow them.
- **Local variables.** Both sides stand in one function, and mostly one of them is a function literal.
- **Channels that tests receive from.** They tell a test that something has happened.
- **Mocks and stubs**, by the names of their types, and code under `examples`.
- **Channels that are closed and never received from**, and those that the code only makes.
- **A comment** that says that the channel is not used yet or reserved for later.
- **Public API**: exported names of packages that other modules can import, see [`[api] public`](../configuration.md#public-api).
- **Which one of several values.** If any code of the project closes the field, all values of the type count as closed.
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).** What generated files do with a channel counts.

## When the finding is wrong

The code for the other side is about to come:

```go
//gokage:ignore dead-channel <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file dead-channel <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
