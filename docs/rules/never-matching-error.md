# `never-matching-error`

**Profile:** architecture · **Severity:** warning · **Category:** Error discipline

Reports questions about an error to which the answer is always no. The branch behind `if err == store.ErrMissing` looks like a case that is taken care of, and it never runs.

## What it catches

- **An error that is always wrapped, and a question that sees only the outermost one:** `==`, a case of `switch err`, a type assertion or a type switch, `os.IsNotExist`, `os.IsExist` or `os.IsPermission`. gokage follows the error back to where it comes from, through the functions of the project. If it is wrapped on every way, with `%w` or by a library such as `github.com/pkg/errors`, the question never finds it. For library functions such as `os.ReadFile` a list in [`models/`](../../models) says what they return. One way that gokage cannot follow is enough for silence.
- **An error variable of the project that nothing returns.** Every use of the variable is a question. The code that made the error is gone, or returns another one by now.

Other linters ask to replace every `==` by `errors.Is`. This rule names those that are broken today.

## Example

```go
func Open(name string) ([]byte, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	return data, nil
}

func main() {
	if _, err := notes.Open("a"); os.IsNotExist(err) {
		os.Exit(2)
	}
```

```text
warning[never-matching-error]: `main.main` asks for `io/fs.ErrNotExist` with `os.IsNotExist`, which never finds it
  --> main.go:30:32
   |
30 |     if _, err := notes.Open("a"); os.IsNotExist(err) {
   |                                   ^^^^^^^^^^^^^^^^^^
   = evidence: `io/fs.ErrNotExist` can come from `os.ReadFile` at internal/notes/files.go:12:26, and is wrapped on every way from there
   = evidence: `os.IsNotExist` does not look at what an error wraps
   = fix: in `main.main`, ask with `errors.Is(err, fs.ErrNotExist)`
   = legit if: the code is not meant to see the wrapped error; then add `//gokage:ignore never-matching-error <reason>`
```

## How to fix

- Ask with `errors.Is` or `errors.As`, which look at what an error wraps.
- Return the error where the failure happens, or delete the variable with the code that waits for it.

## What is left alone and limits

- **A second question on the same line** that looks at what is wrapped, and an error that is unwrapped first, as in `os.IsNotExist(rootCause(err))`.
- **An error that the function also gives to another one of the project**, which answers with yes or no, as in `err == io.EOF || isClosed(err)`.
- **Functions that call `Unwrap` themselves** and so go through the layers.
- **Error variables that somebody else may return**: public API, a variable that an `Is` method answers for, one that holds an error of a library such as `io.EOF`, and one that a test names.
- **Error types that nothing makes.** Only variables count.
- **Errors that became text**, as with `fmt.Errorf("...: %v", err)`. Whoever asks for one of those gets no answer either, and this rule used to report it. In most cases the error could not get there, or the text was meant.
- **Library functions** that the models do not list. A project adds its own with [`errors.returns`](../configuration.md#models).
- **Long or unclear ways.** gokage follows errors through results, parameters, local variables and calls of up to eight functions. It does not follow them through fields, channels, maps or lists, and it stops at a call through an interface or a function value that could run more than eight functions.
- **Conditions on the way.** If the code wraps an error only when it is another one, gokage does not see that.
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).**

## When the finding is wrong

Code that this build leaves out returns the error, or the wrapped error must not be seen here.

```go
//gokage:ignore never-matching-error <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file never-matching-error <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
