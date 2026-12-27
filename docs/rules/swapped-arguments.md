# `swapped-arguments`

**Profile:** experimental · **Severity:** warning · **Category:** Calls

Reports calls in which two arguments carry the names of each other's parameters. If both have the same type, the compiler accepts the call, and the program does the wrong thing.

## What it catches

A call `f(x, y)` of `func f(y, x T)`: the name of each argument is the name of the other parameter, and both parameters have the same type. The name of an argument is that of a variable or of a field, so `f(s.Name, s.Namespace)` counts. Upper and lower case do not. The function may belong to the project, to a library or to the standard library.

## Example

```go
host, port := "localhost", "8080"
fmt.Println(net.JoinHostPort(port, host))
```

```text
warning[swapped-arguments]: `net.JoinHostPort` gets `port` for its parameter `host`, and `host` for `port`
  --> main.go:14:31
   |
14 |     fmt.Println(net.JoinHostPort(port, host))
   |                                  ^^^^
   = evidence: both parameters have the type `string`, so the compiler does not notice
   = fix: swap the two: `host` goes to `host`, and `port` to `port`
   = legit if: the call exchanges the two on purpose; then add `//gokage:ignore swapped-arguments <reason>`
```

## How to fix

Put the arguments in the order of the parameters. If the call is right and the declaration has the two names the wrong way round, rename the parameters.

## What is left alone and limits

- **The two ends of something.** `rename(newPath, oldPath)` takes a change back, and a reply goes from `dst` to `src`. Names with words such as from and to, old and new, left and right, origin and destination, parent and child, or width and height are not reported. The rule misses the mistakes among them.
- **A way back.** If the same function also calls the same function with the two names in the right order, the other call returns to where it began. A call that is wrong beside a right one is missed.
- **Functions that turn something around**, by a word such as inverse, reverse, swap, mirror, undo or restore in their names.
- **The same exchange in several calls.** Then the function is meant that way, and its parameters have misleading names.
- **A comment** at the call that speaks of an exchange, with a word such as reversed, swapped, mirrored or on purpose.
- **Names that say little:** one letter, or two names that differ in a number.
- **One name out of two.** An argument with the name of another parameter is not enough.
- Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).
- Findings are rare: 4 calls in 20 projects, all in one of them.

## When the finding is wrong

The call exchanges the two on purpose:

```go
//gokage:ignore swapped-arguments <reason>
```

Write it above the line or at its end. `//gokage:ignore-file swapped-arguments <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
