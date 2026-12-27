# `false-success`

**Profile:** experimental · **Severity:** warning · **Category:** Error discipline

Reports code that drops the error of a write and then says that it has worked. The user reads "Session cleared.", closes the program, and finds the old session there the next day.

## What it catches

`_ = f()`, or `f()` alone, when all of this is true:

- `f` changes something that lasts: a function of a library such as `os.WriteFile` or `sql.DB.Exec`, a function of the project that ends in one, or a method of an interface with a name such as `UpdatePassword` or `DeleteUser`.
- One of the next three statements reports success, also behind the `if` that the call is in. That can be a text with a word such as saved, updated or removed that the code prints, logs or returns, or an answer with `"success": true` or `"ok": true`.

## Example

```go
func add(s *shelf.Shelf, name string) {
	_ = s.Save(name, "a new book")
	fmt.Println("Book saved.")
}
```

```text
warning[false-success]: the code says "Book saved." whether `internal/shelf.Shelf.Save` has worked or not
  --> main.go:14:2
   |
14 |     _ = s.Save(name, "a new book")
   |     ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
   = evidence: `_ = s.Save(name, "a new book")` assigns the error to `_`
   = evidence: line 15 reports success, and nobody has looked at the error
   = fix: look at the error of `internal/shelf.Shelf.Save` first, and report the failure instead
   = legit if: the text is about something else; then add `//gokage:ignore false-success <reason>`
```

## How to fix

Look at the error, and report the failure in the same place:

```go
if err := s.Save(name, "a new book"); err != nil {
	fmt.Println("The book could not be saved:", err)
	return
}
fmt.Println("Book saved.")
```

## What is left alone and limits

- **A comment** right above, in or beside the call that says why the error does not matter.
- **Texts that say something else**, with a word such as "not", "failed" or "if", and debug logs.
- **Text in other languages** than English, and texts that stand in a constant or a catalog.
- **Books about the work.** The error of a function with a word such as history, cache, audit or last in its name, or in that of its package.
- **What comes after the work.** If the function leaves with a `return`, `continue` or `break` when an earlier call fails, and this error is dropped with `_ =`, somebody has decided that it is on the side. [`dropped-error`](dropped-error.md) may still report it.
- **Calls beside a checked one.** If the function looks at the error of another call of the same function, the text is about that one.
- **Closing and stopping**, starting a process, and deleting something when the text does not speak of it.
- **Functions that log their error** or never fail.
- **Longer ways.** The text has to come within three statements. A `for` or a `select` in between ends the search, as it may wait for the result.
- What gokage does not report here, [`dropped-error`](dropped-error.md) may.
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).**

## When the finding is wrong

An ordinary comment that says why is enough. The comment for gokage works too:

```go
//gokage:ignore false-success <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file false-success <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
