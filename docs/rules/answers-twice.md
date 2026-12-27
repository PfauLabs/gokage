# `answers-twice`

**Profile:** architecture · **Severity:** warning · **Category:** Error discipline

Reports HTTP handlers that answer a request with a failure or a redirect and then go on. Mostly a `return` is missing. The rest of the handler runs with the request that was just refused, stores what it should not, and writes a second answer behind the first.

## What it catches

An `if` without `else` whose last statement answers with a failure, when code after it answers the same request again. The answer can be

- `http.Error`, `http.NotFound` or `http.Redirect`, or a method of gin such as `AbortWithStatusJSON`,
- or a function of the project that does nothing but answer with one of these.

The second answer can come from any function that gets the writer and writes to it, through the functions of the project.

## Example

```go
func set(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
	}
```

```text
warning[answers-twice]: `main.set` goes on after it has answered with a failure
  --> main.go:23:3
   |
23 |         http.Error(w, "use POST", http.StatusMethodNotAllowed)
   |         ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
   = evidence: the branch ends with `http.Error(w, "use POST", http.StatusMethodNotAllowed)` and does not return
   = evidence: `net/http.Error` answers the same request again after it
   = fix: in `main.set`, return after `http.Error(w, "use POST", http.StatusMethodNotAllowed)`
   = legit if: both calls belong to one answer; then add `//gokage:ignore answers-twice <reason>`
```

## How to fix

Return right after the answer.

## What is left alone and limits

- **Branches after which nothing answers.** A handler that only counts or logs from there on is fine.
- **`w.WriteHeader(status)`** in a branch. The code after it writes the body.
- **A comment** beside or inside of the branch.
- **Helpers that never return**, because they end with `panic(http.ErrAbortHandler)`.
- **Other frameworks.** gokage knows `net/http` and gin. The lists `http.errors` and `http.answers` take more functions, see [the configuration](../configuration.md#models).
- **Answers through an interface of the project** or a function value.
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).**

## When the finding is wrong

```go
//gokage:ignore answers-twice <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file answers-twice <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
