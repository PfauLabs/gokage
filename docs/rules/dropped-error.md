# `dropped-error`

**Profile:** experimental · **Severity:** warning · **Category:** Error discipline

Reports errors that the code drops for everybody to see, with `_ =`, `v, _ :=` or `return nil`, where that may matter. Whoever writes this has mostly thought of it: of the findings judged so far two in five were worth a change. Read a finding as a question. [`silent-error`](silent-error.md) has the losses that the code does not show, and [`false-success`](false-success.md) those after which it claims that all went well.

## What it catches

- **A lost write.** `_ = f()`, when a library function changes something that lasts or that others see, such as `os.WriteFile`, `sql.Tx.Commit` or an HTTP request.
- **A write that everybody else checks.** `f()` or `_ = f()` for a function of the project that ends in such a call, a few calls further on. The project has to show that the error matters: at least two other functions look at it and nobody else drops it, or nine of ten calls look at it and there are five of them, or the same function looks at the error of another such call. The finding says how many do.
- **A directory or a command.** `os.MkdirAll` or `exec.Cmd.Run`, when the same function returns the error of another such call.
- **Data that does not decode.** `if err != nil { return nil }` or `return nil, nil` after `json.Unmarshal` and the like, after a query of `database/sql`, or after a function of the project whose name starts with `decode`, `unmarshal` or `deserialize`. The function has to return other errors: one that never does has made up its mind. Any function of the project counts when the same function returns the error of another call of it.
- **A query for one row** whose `Scan` fails, when the function returns a value with a nil error and has not asked for `sql.ErrNoRows` before that. A database that is down looks like a row that is missing.
- **A nil that is used.** `v, _ := f()`, when `v` is a pointer, an interface or a function that is nil after a failure, and the code goes on to use it: `v.Name`, `v.Close()`, `*v` or `v()`. Unless `v` has a method that accepts nil, the program panics there. If the library function takes a text, that has to be a parameter, a field with a struct tag, an element of a list, or one that the function has put together.

All but the nil from a library count only inside of a function that returns an error, and so could pass this one on. A write that everybody else checks counts elsewhere too, if the code has not even written `_ =`, or if the name of the callee starts with a word such as `save`, `store`, `set` or `update`: a handler can still tell the user.

For a nil that is used gokage reads the functions of the project: one of their `return` statements has to give a literal `nil` together with an error. The standard library is taken to keep that custom.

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
warning[dropped-error]: `main.run` drops the error of `internal/store.Store.Add`
  --> main.go:21:2
   |
21 |     _ = s.Add("milk")
   |     ^^^^^^^^^^^^^^^^^
   = evidence: `_ = s.Add("milk")` assigns the error to `_`
   = evidence: it can fail for a reason: `internal/store.Store.Add` -> `internal/store.Store.save` -> `net/http.Post`
   = evidence: 2 other calls of it look at the error
   = fix: in `main.run`, return or handle the error of `internal/store.Store.Add`, or say in a comment why it does not matter
   = legit if: the error cannot happen or does not matter here; then add `//gokage:ignore dropped-error <reason>`
```

## How to fix

- Return the error, with some words about what was tried, or treat it as the other calls do.
- If the failure does not matter, say why in a comment. Any comment right above, in or beside the statement ends the finding:

```go
if err := json.Unmarshal(data, &tags); err != nil {
	// Old stores have a file without quotes here.
	return nil, nil
}
```

## What is left alone and limits

- **Failures that are answers.** `return nil` after `os.Stat`, `os.ReadFile`, `exec.LookPath`, a parser or most other calls is not reported: of such findings in real projects about one in five was worth a change. After a decoder, a value that somebody has chosen for the failure is an answer as well: `return false, nil`, `return 0, nil`, `return "", nil` or `return &Usage{}, nil`. So is a return that hands out what the decoder has got.
- **Rows that do not scan.** `if err := rows.Scan(&id); err != nil { continue }` leaves a row out. It takes a NULL or a wrong type to get there, and in real projects two of 21 were worth a change.
- **Data that is decoded again.** Every caller of an unexported function gives the same data to the same decoder and looks at the error.
- **No second opinion.** `_ = save()` is not reported when nobody else calls `save`, when a second place drops the error too, or when only one other function looks at it.
- **Functions that log their error** have told somebody.
- **Values that are only empty after a failure.** `n, _ := count()` with a number, a text, a slice or a struct, and a pointer that is only handed on. A nil `*os.File` gives errors and does not panic.
- **Results that the code checks.** After `v, _ := f()`, a later `if v == nil` counts as handling the failure. So does a question about another result of the call, such as `if !ok`.
- **Failures that show up anyway.** A directory that cannot be made or a file that cannot be moved, when a later call of the function gets the same path and its error is checked.
- **Cleaning up:** code that leaves with another error, a deferred literal, a function whose name ends something, a command with an argument like `"kill-session"`, or `_ = db.Exec("DELETE ...")`.
- **Copies,** as for [`silent-error`](silent-error.md#what-is-left-alone-and-limits).
- Functions of the project that start a process, and calls in a function whose name starts with `get`, `load`, `read`, `find`, `list` or `lookup`.
- **Interfaces of the project.** What stands behind a method of an interface is not followed to a write, and the nil that it gives cannot be read. Nor can that of libraries of others and of function values.
- **A custom.** When the project uses a value and leaves out the error of one function in three places or more, it has decided. So has a file with three times `_ =` before the same library function.
- **Constant arguments** of a library function, as in `url.Parse("https://example.com")`.
- **A new value on one path only.** Any assignment to the variable ends the search, also one inside of an `if`.
- **Functions that never fail.** A function of the project whose every `return` gives a nil error, or the error of another such function, is not worth a check. The same goes for a call with a constant for which the function returns nil before anything can fail, as in `if id == NoID { return background, nil }`.
- **Books about the work.** A function with a word such as history, cache, audit or last in its name, and `_ = store.SetDone(key, true)`: what is done is only done again.
- **`ROLLBACK` and `CREATE INDEX`** given to `Exec`.
- **State that is written again.** A status, a flag or a time stamp that the next run repairs looks like any other write. These are most of the findings that are wrong.
- **Callbacks that walk through files.** In them, `return nil` means to go on with the next file.
- **Comments a little further away.** The doc comment of the function counts when it promises to go on, with words like "ignores", "best effort" or "falls back", or for a decoder "malformed" or "corrupt". So does a comment about failure above an `if` around the statement. gokage does not judge what a comment says.
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).**

## When the finding is wrong

An ordinary comment that says why is enough. The comment for gokage works too:

```go
//gokage:ignore dropped-error <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file dropped-error <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
