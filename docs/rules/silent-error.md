# `silent-error`

**Profile:** architecture · **Severity:** warning · **Category:** Error discipline

Reports errors that production code loses where the code does not show it, so that a result is wrong or data is gone. The program goes on as if all had worked, and the trouble shows up later, somewhere else. What the code drops for everybody to see, with `_ =` or `return nil`, is left alone, since whoever writes that has thought of the error. If it then says that all went well, [`false-success`](false-success.md) reports it.

## What it catches

- **A loop that nobody asks.** `for rows.Next()` and `for scanner.Scan()` also stop when reading fails. Without a call of `rows.Err()` a part of the data looks like all of it. Any type counts whose loop method stands beside an `Err() error`. For `sql.Rows`, `bufio.Scanner` and a few more, a call of `Err()` inside of the loop does not count: a failure ends the loop, so the body never sees it. The error of `rows.Close()` does not tell: it is nil after a failed loop.
- **A result that holds the error.** `db.Delete(&user)` of gorm returns a value with the field `Error`. As a statement, nobody can read it. `Find` counts where the function returns an error or asks for the list, `Count`, `Scan` and `Pluck` only where the code decides by the result: a count that fails is 0, so the first visitor becomes the administrator.
- **A table or an archive that is cut off.** `w.Flush()` of a `csv.Writer` returns nothing, and only `w.Error()` says that the disk was full. The `Close` of a zip, tar or gzip writer writes the end of the file, so `defer w.Close()` can leave one that nobody can open.
- **A write that nobody looks at.** `f()` as a statement, when a library function changes something that lasts or that others see, such as `os.WriteFile`, `sql.Tx.Commit` or an HTTP request.
- **The wrong error.** `if err != nil { return tx.Rollback() }` gives nil when the rollback works, so the caller takes the failure for success. `if resp.StatusCode != 200 { return err }` does the same when the code has left with every other value of `err` before.
- **An error that comes too late.** `defer func() { err = f.Close() }()`, when `err` is a variable of the function. The results are given away before the deferred function runs, so only a named result can still take the error. A declaration with `:=` in a block often hides the result of the same name.
- **An error that is passed too early.** `defer done(err)` reads `err` where it stands. If the code assigns to it later, `done` always gets the old value.
- **An error that only the first caller gets.** `once.Do(func() { c.data, err = load() })` in a function that returns its own `err`. Whoever calls next gets nil and a `c.data` that was never loaded. It counts when the literal sets up something that stays, or calls a function of the project, and not in a function that closes or ends something.
- **A thing that is not put back.** `os.Rename(backup, path)`, even with `_ =`, by the name of what is moved: `backup`, `old`, `orig`, `stashed` and the like. In code that leaves with another error it counts when the line before has removed what was at `path`, so that the user is left with neither.
- **"Not found" for every failure.** A branch that returns a text like "symbol not found" after a function of the project has failed, and does not look at the error.
- `if err != nil {}`.

Most of these count only inside of a function that returns an error, and so could pass this one on. In any function count: the result that holds the error, the table that is cut off, a thing that is not put back, an error that is passed too early, and `if err != nil {}`. A loop over rows counts where the function says something when the query fails, as a handler does, or asks other rows for their error.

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
- If the failure does not matter, say why in a comment. Any comment right above, in or beside the statement ends the finding. For the wrong error, a result that holds the error and a thing that is not put back, the comment has to speak of a failure.

## What is left alone and limits

- **Loops that may be asked elsewhere:** the code hands the scanner or the rows to another function, or has got them from its caller. Loops over text in memory, loops after which the function returns an error in any case, and loops on `x.Next() == kind` are left alone too. So are loops with a limit of their own, such as `x.Next() && n < 10`, and those with a comment below that names `rows.Err`.
- **Loops in a transaction.** After `tx.Query()`, what ends the loop ends the transaction too, and the next call or the commit says so. That is not sure for every database.
- **Scanners that look for one line** and have a plain answer when there is none.
- **Iterators whose `Close` is checked,** except for `sql.Rows`.
- **Numbers that are only shown.** gokage does not see that a list of a few metrics may be incomplete, and reports the loop that makes it.
- **Failures that show up anyway.** A write to an open file, when a later call of the function gets the same path or file and its error is checked. gokage does not look whether both are on the same branch.
- **Copies.** `os.WriteFile` to a path whose name speaks of a cache, a failure, debugging or a process number, and a text that the function also returns or stores in a field. So is a commit when the function shows only queries on the transaction.
- **Directories and commands.** `os.MkdirAll` and `exec.Cmd.Run` fail visibly a little later, as a rule.
- **Cleaning up.** A call while another error is on its way out, in a deferred literal, or in a function whose name ends something. The end of an archive counts in a deferred literal, but not while another error is on its way out.
- **Writers that lose nothing:** those on a `bytes.Buffer` or a `strings.Builder`, the terminal, the answer to an HTTP request, or a `bufio.Writer`, which keeps the error for its own `Flush`.
- **Harmless errors.** Closing, removing and printing, writes to a hash, and more. `os.Chmod` is not in the list of writes. The lists are in [`models/`](../../models). A project adds its own functions in [gokage.toml](../configuration.md#models).
- **`io.Copy` and `io.ReadAll`** count as harmless, because they often drain a body. A copy to a file that fails half way is missed, and so is `defer f.Close()` on a file that the function has written.
- **Statements without `_ =`.** Only writes that are named in the models are reported. `errcheck` finds all others.
- **Function literals** in package variables are not checked.
- **Deferred assignments that somebody reads**: the rest of the deferred function, such as a line that logs the error, or another function literal.
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).**
- **Comments a little further away.** The doc comment of the function counts when it promises to go on, with words like "ignores", "best effort" or "falls back". So does a comment about failure above an `if` around the statement. gokage does not judge what a comment says.
- **Errors that are only logged.** A branch that logs the error and then reports success has told somebody. A rule about that existed, and of its findings about one in eight was worth a change.

## When the finding is wrong

The call cannot fail here, or its error does not matter. An ordinary comment that says why is enough. The comment for gokage works too:

```go
//gokage:ignore silent-error <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file silent-error <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
