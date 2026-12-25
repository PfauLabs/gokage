# `inconsistent-error`

**Profile:** experimental · **Severity:** warning · **Category:** Error discipline

Reports `f()` and `_ = f()` where other calls of the same function look at the error. Whether that matters depends on what the call is for, so read the finding as a question.

## What it catches

- **A write that everybody else checks.** A function of the project changes something that lasts or that others see, itself or a few calls further on. At least two other functions look at its error and nobody else drops it, or nine of ten calls look at it and there are five of them, or the same function looks at the error of another such call. The finding says how many do.
- **A directory or a command.** `os.MkdirAll` or `exec.Cmd.Run`, when the same function returns the error of another such call.

A function that returns no error counts for the first kind too, if the code has not even written `_ =`, or if the name of the callee starts with a word such as `save`, `store`, `set` or `update`: a handler can still tell the user.

## Example

```go
func run(dir string) error {
	s, err := store.Open(dir)
	if err != nil {
		return err
	}

	_ = s.Add("milk")
```

```text
warning[inconsistent-error]: `main.run` drops the error of `internal/store.Store.Add`
  --> main.go:21:2
   |
21 |     _ = s.Add("milk")
   |     ^^^^^^^^^^^^^^^^^
   = evidence: `_ = s.Add("milk")` assigns the error to `_`
   = evidence: it can fail for a reason: `internal/store.Store.Add` -> `internal/store.Store.save` -> `net/http.Post`
   = evidence: 2 other calls of it look at the error
   = fix: in `main.run`, return or handle the error of `internal/store.Store.Add`, or say in a comment why it does not matter
   = legit if: the error cannot happen or does not matter here; then add `//gokage:ignore inconsistent-error <reason>`
```

## How to fix

- Treat the error as the other calls do.
- If it does not matter here, say why in a comment right above, in or beside the statement. That ends the finding.

## What is left alone and limits

- **No second opinion.** `_ = save()` is not reported when nobody else calls `save`, when a second place drops the error too, or when only one other function looks at it.
- **Functions that log their error** have told somebody.
- **Cleaning up:** code that leaves with another error, a deferred literal, a function whose name ends something, or a command with an argument like `"kill-session"`.
- Functions of the project that start a process, and calls in a function whose name starts with `get`, `load`, `read`, `find`, `list` or `lookup`.
- What stands behind a method of an interface of the project is not followed to a write.
- **State that is written again.** A status, a flag or a time stamp that the next run repairs looks like any other write. These are most of the findings that are wrong.

## When the finding is wrong

An ordinary comment that says why is enough. The comment for gokage works too:

```go
//gokage:ignore inconsistent-error <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file inconsistent-error <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
