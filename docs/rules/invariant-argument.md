# `invariant-argument`

**Profile:** architecture · **Severity:** warning · **Category:** Needless abstractions

Reports parameters that every call leaves empty, or sets to the same `bool`. Part of the function serves nobody, and whoever reads a call has to find out what the extra argument is for.

## What it catches

- Every call passes `nil`, `""`, `false` or `true`.
- Every call passes `0`, and the function compares the parameter with a constant.
- No call passes anything for a variadic parameter, and the function compares its length with a constant.

There have to be two calls at least, one of them in production code. Calls in tests count like the others: a parameter that only a test uses has a purpose.

## Example

```go
// Send is never asked to send a draft.
func Send(c *Client, to, text string, draft bool) error {
	if draft {
		return errors.New("drafts stay here")
	}
	_, err := fmt.Fprintln(c.Out, to, text)
	return err
}
```

```text
warning[invariant-argument]: every call of `internal/mail.Send` passes `false` for `draft`
  --> internal/mail/mail.go:24:6
   |
24 | func Send(c *Client, to, text string, draft bool) error {
   |      ^^^^
   = evidence: 2 calls: main.go:22:22, main.go:25:22
   = fix: delete the parameter `draft` of `internal/mail.Send` and the code that only another value reaches
   = legit if: a call that passes something else for `draft` is about to come; then add `//gokage:ignore invariant-argument <reason>`
```

## How to fix

Delete the parameter, the argument in each call, and the code that only another value reaches. If the parameter was the only difference between two functions, one of them may go too.

## What is left alone and limits

- **Other texts and numbers.** `setHeader(req, "Accept")` is as general as it reads, even if all calls pass `"Accept"`. On the corpus, about two of three such findings were not worth a change.
- **Constants with a name**, variables and functions. They can change in one place, or in another build.
- **Conventions.** Two other methods of the type or functions of the file have the same parameter, or two other functions whose names start with the same word, as in `NewCmdList(f, runF)`. One is enough if its name differs in one word or a number or goes on after this one, and its own calls pass different values: `getBool` and `getString`, `newAction` and `newSharedAction`, `Start` and `StartLoop`.
- **`0` and missing variadic arguments**, unless the function compares the parameter or its length with a constant, as in `if limit > 0`. Without such a check, `pad(buf, 0)` is an ordinary call.
- **Pairs** such as `lo` and `hi`, `minLen` and `maxLen`, `x` and `y` or `width` and `height`. `clamp(n, 0, 5)` reads better than a clamp with one end.
- **Empty structs.** `notify(Closed{})` says something by its type, and `rank(Weights{})` asks for the defaults.
- **Functions with a `//nolint:unparam` comment**, or one such as "TODO: use".
- **Setters** such as `SetReady(true)`: functions whose only parameter is a `bool`.
- **`...any`**, which formatting functions have for their arguments.
- **Functions that are values** and methods that an interface asks for. Their callers decide what to pass.
- **Calls behind a constant condition** such as `if debug` are not analyzed. If a function has one, nothing is said about it.
- **Values that travel through another function.** `f(false)` calls `g(fast)`: only `f` is reported, and `g` after `f` is fixed.
- A parameter that already has the name `_` is left to linters for unused parameters.
- **Public API**: exported names of packages that other modules can import, see [`[api] public`](../configuration.md#public-api).
- **Names in templates** and in files of other build configurations: a name that occurs there may have more users.
- **Generated files and [code of others](../rules.md#files-without-findings)**, and files for some systems only.

## When the finding is wrong

A call that passes something else is about to come. Say so:

```go
//gokage:ignore invariant-argument <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file invariant-argument <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
