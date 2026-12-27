# `error-source-erasure`

**Profile:** experimental · **Severity:** warning · **Category:** Error discipline

Reports code that makes a new error from the text of another one, although a caller asks for that other error with `errors.Is` or `errors.As`. The caller never gets the answer it was written for.

## What it catches

gokage starts at the question and follows the error back to where it comes from. A finding needs all three:

- **A question** in production code: `errors.Is`, `errors.As`, `errors.AsType`, `os.IsNotExist` and its kind, `==`, a case of `switch err`, a type assertion or a type switch. It asks for a variable such as `store.ErrMissing` or for a concrete type.
- **A source.** The function that the error comes from can return exactly this error, itself or wrapped with `%w`. For library functions such as `os.ReadFile` a list in [`models/`](../../models) says what they return.
- **One place on the way that keeps only the text:** `fmt.Errorf` with `%v`, `%s` or `%q`, `errors.New(err.Error())`, or `errors.New(fmt.Sprintf(...))`.

`fmt.Errorf` with `%v` and nobody who asks is no finding.

The second kind of finding is a question that sees only the outermost error: `==`, a type assertion, `os.IsNotExist`, `os.IsExist` or `os.IsPermission`. If the error is wrapped on every way that leads there, with `%w` or by a library such as `github.com/pkg/errors`, the answer is always no. One way that gokage cannot follow is enough for silence.

The third kind is a question for an error variable of the project that nothing returns. Every use of the variable is a question, so the answer is always no: the code that made the error is gone, or returns another one.

## Example

```go
func Show(name string) (string, error) {
	text, err := store.Get(name)
	if err != nil {
		return "", fmt.Errorf("show %s: %v", name, err)
	}
```

```text
warning[error-source-erasure]: `internal/notes.Show` keeps only the text of an error, and `main.main` asks for `internal/store.ErrMissing` later
  --> internal/notes/notes.go:16:14
   |
16 |         return "", fmt.Errorf("show %s: %v", name, err)
   |                    ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
   = evidence: `internal/store.ErrMissing` can come from `internal/store.Get` at internal/store/store.go:23:41; main.go:18:5 asks for it with `errors.Is`, which never finds it behind `fmt.Errorf` with `%v`
   = fix: in `internal/notes.Show`, write `%w` instead of `%v` for the error in `fmt.Errorf`
   = legit if: callers of `internal/notes.Show` must not learn about `internal/store.ErrMissing`; then add `//gokage:ignore error-source-erasure <reason>`
```

## How to fix

- Write `%w` in place of `%v`. The text stays the same.
- Return the error as it is when there is nothing to add.
- If the caller asks with `==`, a type assertion or `os.IsNotExist`, change that to `errors.Is` or `errors.As`, which look inside.

## What is left alone and limits

- **A function that asks itself.** After `if errors.Is(err, ErrX) { return ... }`, also through a helper such as `isMissing(err)`, the error that is turned into text is another one.
- **A function on the way that returns something else for it.** The same question, a case of a type switch or a type assertion ends the way of that error there. A helper such as `isMissing(err)` is understood only in the function that makes the text.
- **A call that wraps another error.** `fmt.Errorf("%w: %v", ErrOurs, err)` has made its choice, although two `%w` are possible since Go 1.20.
- **The same error arrives on another way.** When the caller also gets the error whole from the same place, the code may tell the two ways apart: a note that is missing, and something missing that the note needs. The errors of a context mean the same everywhere and are reported.
- **Text made of text.** An error that loses its source twice on the way is not reported.
- **A comment** above, in or beside the call, or a few lines above it in the same function if it speaks of wrapping or `%w`.
- **An error that is taken out first**, as in `os.IsNotExist(rootCause(err))`, and a second question on the same line that looks at what is wrapped.
- **An error that nothing returns** is not reported when it is public API, when an `Is` method answers for it, when it holds an error of somebody else such as `io.EOF`, when a test names it, or when it is a type.
- **Questions of tests** do not count.
- **Own error types.** `&MyError{Text: err.Error()}` is not reported.
- **Library functions** that the models do not list. A project adds its own with [`errors.returns`](../configuration.md#models).
- **Long or unclear ways.** gokage follows errors through results, parameters, local variables and calls of up to eight functions. It does not follow them through fields, channels, maps or lists, and it stops at a call through an interface or a function value that could run more than eight functions.
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).**

## When the finding is wrong

Callers must not learn about the source, for example because the error leaves the process.

```go
//gokage:ignore error-source-erasure <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file error-source-erasure <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
