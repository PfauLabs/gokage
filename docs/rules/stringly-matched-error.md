# `stringly-matched-error`

**Profile:** experimental · **Severity:** warning · **Category:** Error discipline

Reports code that searches the text of an error to find out what went wrong, when the project itself makes that error with that text. Somebody who improves the message breaks the caller, and no compiler or test says so.

## What it catches

- `strings.Contains`, `strings.HasPrefix`, `strings.HasSuffix`, `strings.EqualFold`, `strings.Index` and `==` with a constant.
- Regular expressions whose pattern is a constant, also in a variable of the package.

They count on `err.Error()` and on `fmt.Sprintf("%v", err)`, also after `strings.ToLower`, `strings.ToUpper` or `strings.TrimSpace`. The error has to come from an `errors.New` or `fmt.Errorf` of the project whose constant part holds the text. gokage follows it from there through the functions that return it. The finding names both places. One function is one finding, however many texts it knows.

## Example

```go
	_, err := notes.Show("milk")
	if err != nil && strings.Contains(err.Error(), "no such note") {
		fmt.Println("nothing yet")
	}
```

```text
warning[stringly-matched-error]: `main.main` tells an error that `internal/notes.Show` makes by its text
  --> main.go:17:19
   |
17 |     if err != nil && strings.Contains(err.Error(), "no such note") {
   |                      ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
   = evidence: `strings.Contains` at main.go:17:19 looks for "no such note", which is written at internal/notes/notes.go:18:14
   = fix: declare a variable for this error in `internal/notes`, such as `var ErrX = errors.New(...)`, wrap it with `%w` in `internal/notes.Show`, and ask for it with `errors.Is`
   = legit if: the same text also comes from another program, and nothing else tells that error; then add `//gokage:ignore stringly-matched-error <reason>`
```

## How to fix

- Declare a variable for the error next to the code that makes it, and wrap it: `fmt.Errorf("%w: %q", ErrNoNote, name)`. Ask with `errors.Is(err, notes.ErrNoNote)`.
- If callers need more than a yes or no, such as the name of the field that is wrong, declare a type and ask with `errors.As`.
- If the variable exists, use it. The finding says so.

## What is left alone and limits

- **Errors of others.** The text of a database, a command or a server is often all there is.
- **One constant for both.** When the code that makes the error and the code that looks for it use the same constant, the texts cannot part.
- **Texts that look like those of others.** When a function also looks for a text that nobody in the project writes, it is about the errors of another program, and an error of the project with such a text imitates them.
- **Texts from another process.** The error can also come from a field with a tag, such as `Error string` with `json:"error"` behind it, or code compares such a field with the same text. No variable survives that way, so the wording is a part of the protocol.
- **An error that is gone already.** After `if errors.Is(err, ErrBusy) { return ... }` a search for the text of `ErrBusy`, or of an error that wraps it, looks for something else.
- **A decision in words.** A comment at the search, at the line that makes the string, of the function around them or of the variable with the pattern. It has to quote the text or speak of messages, wording, phrases or substrings.
- **Two texts in one condition.** For `a && b`, an error has to have both.
- **Single words** such as `"remote"`, and labels such as `"error: "`. Too many errors have them.
- **Texts from arguments.** `fmt.Errorf("%s failed", what)` is not found by a search for the value of `what`.
- **`Error` methods.** The text that a type of the project puts together in its `Error` method is not known.
- **Accidents.** A search that is meant for the message of another program can match one of the project by chance. The finding is right that it matches. A library that makes the same text as the project is not noticed either: gokage does not read what libraries write.
- **Long or unclear ways.** gokage follows errors through results, parameters, local variables and calls of up to eight functions. It does not follow them through fields, channels, maps or lists, and it stops at a call through an interface or a function value that could run more than eight functions.
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).**

## When the finding is wrong

The same text also comes from another program, and nothing else tells that error.

```go
//gokage:ignore stringly-matched-error <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file stringly-matched-error <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
