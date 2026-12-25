# `silent-error`

**Profile:** experimental · **Severity:** warning · **Category:** Error discipline

Reports errors that production code loses without a word, where the loss gives a wrong result or loses data. The program goes on as if all had worked, and the trouble shows up later, somewhere else.

## What it catches

- **A loop that nobody asks.** `for rows.Next()` and `for scanner.Scan()` also stop when reading fails. Without a call of `rows.Err()` a part of the data looks like all of it. Any type counts whose loop method stands beside an `Err() error`. For `sql.Rows`, `bufio.Scanner` and a few more, a call of `Err()` inside of the loop does not count: a failure ends the loop, so the body never sees it. The error of `rows.Close()` does not tell: it is nil after a failed loop.
- **A row that is left out.** `if err := rows.Scan(&id); err != nil { continue }` makes the result shorter, and nobody learns about it.
- **A table that is cut off.** `w.Flush()` of a `csv.Writer` returns nothing. Only `w.Error()` says that the disk was full.
- **Data that does not decode.** `if err != nil { return nil }` or `return nil, nil` after `json.Unmarshal` and the like, or after a function of the project whose name starts with `decode`, `unmarshal` or `deserialize`. The function has to return other errors: one that never does has made up its mind.
- **A query for one row** whose `Scan` fails, when the function returns a value with a nil error and has not asked for `sql.ErrNoRows` before that. A database that is down looks like a row that is missing.
- **"Not found" for every failure.** A branch that returns a text like "symbol not found" after a function of the project has failed, and does not look at the error.
- **A lost write.** `_ = f()`, `f()` or `defer f()`, when a library function changes something that lasts or that others see, such as `os.WriteFile`, `sql.Tx.Commit`, an HTTP request or the `Close` of a zip archive.
- **A write that everybody else checks.** The same for a function of the project that ends in such a call, a few calls further on. The project has to show that the error matters: at least two other functions look at it and nobody else drops it, or nine of ten calls look at it and there are five of them, or the same function looks at the error of another such call. The finding says how many do.
- **A nil that is used.** `v, _ := f()`, when `v` is a pointer, an interface or a function that is nil after a failure, and the code goes on to use it: `v.Name`, `v.Close()`, `*v` or `v()`. Unless `v` has a method that accepts nil, the program panics there.
- **An error that comes too late.** `defer func() { err = f.Close() }()`, when `err` is a variable of the function. The results are given away before the deferred function runs, so only a named result can still take the error. A declaration with `:=` in a block often hides the result of the same name.
- **An error that is passed too early.** `defer done(err)` reads `err` where it stands. If the code assigns to it later, `done` always gets the old value.
- `if err != nil {}`.

All but the last two count only inside of a function that returns an error, and so could pass this one on. A nil that is used counts elsewhere too, if a library function has parsed a text from a variable or a field, such as an address from the configuration: the program panics there. A write that everybody else checks counts elsewhere too, if the code has not even written `_ =`, or if the name of the function starts with a word such as `save`, `store`, `set` or `update`: a handler can still tell the user.

For a nil that is used gokage reads the functions of the project: one of their `return` statements has to give a literal `nil` together with an error. The standard library is taken to keep that custom.

## Example

```go
for rows.Next() {
	var title string
	if err := rows.Scan(&title); err != nil {
		continue
	}
	out = append(out, title)
}
return out, nil
```

```text
warning[silent-error]: `internal/store.titles` never asks whether a failure has ended its loop
  --> internal/store/rows.go:23:6
   |
23 |     for rows.Next() {
   |         ^^^^^^^^^^^
   = evidence: `for rows.Next()` also stops when reading fails, and nothing calls `rows.Err()`
   = fix: in `internal/store.titles`, return the error of `rows.Err()` after the loop
   = legit if: a part of the input is good enough; then add `//gokage:ignore silent-error <reason>`
```

## How to fix

- Return the error, with some words about what was tried.
- Or handle it: try again, use another source, tell the user.
- If the failure does not matter, say why in a comment. Any comment right above, in or beside the statement ends the finding:

```go
if err := json.Unmarshal(data, &tags); err != nil {
	// Old stores have a file without quotes here.
	return nil, nil
}
```

## What is left alone and limits

- **Failures that are answers.** `return nil` after `os.Stat`, `os.ReadFile`, `exec.LookPath`, a parser or most other calls is not reported: of such findings in real projects about one in five was worth a change. The fifth is missed. After a decoder, a value that somebody has chosen for the failure is an answer as well: `return false, nil`, `return 0, nil`, `return "", nil` or `return &Usage{}, nil`. So is a return that hands out what the decoder has got.
- **Failures that show up anyway.** A directory that cannot be made, a file that cannot be moved, or a write to an open file, when a later call of the function gets the same path or file and its error is checked. gokage does not look whether both are on the same branch. The same holds for data that every caller of an unexported function gives to the same decoder again. After `os.WriteFile` the rest may work with half a file, so it is reported.
- **Values that are only empty after a failure.** `n, _ := count()` with a number, a text, a slice or a struct, and a pointer that is only handed on.
- **Results that the code checks.** After `v, _ := f()`, a later `if v == nil` counts as handling the failure. So does a question about another result of the call, such as `if !ok`.
- **Loops that may be asked elsewhere:** the code hands the scanner or the rows to another function, or has got them from its caller. Loops over text in memory, loops whose next statement returns an error anyway, and loops on `x.Next() == kind` are left alone too. So are loops with a limit of their own, such as `x.Next() && n < 10`, and those with a comment below that names `rows.Err`.
- **Cleaning up.** `_ = f()` while another error is on its way out, in a deferred literal, in a function whose name ends something, or for a command with an argument like `"kill-session"`.
- **What others think of an error.** `_ = save()` is not reported when nobody else calls `save`, when a second place drops the error too, or when only one other function looks at it. Functions of the project that start a process, and calls in a function whose name starts with `get`, `load`, `read`, `find`, `list` or `lookup`, are left alone as well.
- **Interfaces of the project.** What stands behind a method of an interface is not followed to a write, and the nil that it gives cannot be read. Nor can that of libraries of others and of function values.
- **A custom.** When the project uses a value and leaves out the error of one function in three places or more, it has decided. So has a file with three times `_ =` before the same library function.
- **Writers that lose nothing:** those on a `bytes.Buffer` or a `strings.Builder`, the terminal, the answer to an HTTP request, or a `bufio.Writer`, which keeps the error for its own `Flush`.
- **Constant arguments** of a library function, as in `url.Parse("https://example.com")`.
- **A new value on one path only.** Any assignment to the variable ends the search, also one inside of an `if`.
- **Harmless errors.** Closing, removing and printing, writes to a `strings.Builder` or a hash, and more. `os.Chmod` is not in the list of writes. The lists are in [`models/`](../../models). A project adds its own functions in [gokage.toml](../configuration.md#models). What a `Close` method of the project does is read, not assumed.
- **Functions that never fail.** A function of the project whose every `return` gives a nil error, or the error of another such function, is not worth a check. The same goes for a call with a constant for which the function returns nil before anything can fail, as in `if id == NoID { return background, nil }`.
- **Deferred assignments that somebody reads**: the rest of the deferred function, such as a line that logs the error, or another function literal.
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).**
- **Callbacks that walk through files.** In them, `return nil` means to go on with the next file.
- **Comments a little further away.** The doc comment of the function counts when it promises to go on, with words like "ignores", "best effort" or "falls back", for a row that is left out "skipped", or for a decoder "malformed" or "corrupt". So does a comment about failure above an `if` around the statement.
- **Statements without `_ =`.** Only writes that are named in the models, and those of the project that others check, are reported. `errcheck` finds all others.
- **Functions that return no error** and decode data, or take a command that failed for "no changes", are missed: `return false` is an answer too often.
- **`io.Copy` and `io.ReadAll`** count as harmless, because they often drain a body. A copy to a file that fails half way is missed.
- **Function literals** in package variables are not checked.
- **Comments.** gokage does not judge what a comment says. A comment about something else hides the finding as well.
- **Errors that are only logged.** A branch that logs the error and then reports success has told somebody. A rule about that existed, and of its findings about one in eight was worth a change.

## When the finding is wrong

The call cannot fail here, or its error does not matter. An ordinary comment that says why is enough. The comment for gokage works too:

```go
//gokage:ignore silent-error <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file silent-error <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
