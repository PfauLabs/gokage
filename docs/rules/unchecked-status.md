# `unchecked-status`

**Profile:** experimental · **Severity:** warning · **Category:** Error discipline

Reports HTTP answers that the code saves or decodes while nobody looks at the status. For `net/http` a 404 or a 500 is no error. The page that explains the failure ends up in the file, or decodes to an empty value that looks like a real one.

## What it catches

A response from `http.Get`, `(*http.Client).Do` and the like, or from a function of the project that hands such a response on, when neither the function nor one that gave it the response reads `StatusCode` or `Status`, and

- the body goes into a file, with `io.Copy` or `os.WriteFile`,
- or it is decoded from JSON or XML into a struct, and the function returns that without a look at any of its fields.

## Example

```go
	resp, err := http.Get(host + "/archive")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
```

```text
warning[unchecked-status]: `main.download` saves the body of an HTTP answer without a look at the status
  --> main.go:39:15
   |
39 |     if _, err := io.Copy(f, resp.Body); err != nil {
   |                  ^^^^^^^^^^^^^^^^^^^^^
   = evidence: `net/http.Get` gives the answer at main.go:30, and it is no error for it when the server says 404 or 500
   = evidence: `io.Copy(f, resp.Body)` then writes the page that explains the failure into the file
   = fix: in `main.download`, return an error if `StatusCode` is not the expected one, before the body is used
   = legit if: the server answers every request with 200; then add `//gokage:ignore unchecked-status <reason>`
```

## How to fix

Compare `resp.StatusCode` with what the server should give, and return an error with the status in it before the body is used. A wrapper that all requests go through is a good place.

## What is left alone and limits

- **Answers that tell of a failure themselves.** The struct has a field whose name or tag has a word such as `error`, `code`, `message` or `status`.
- **Answers that go to `os.Stdout` or `os.Stderr`.** Somebody sees the page.
- **A look at the result.** An `if` or a loop over what was decoded, or a function that gets it.
- **Functions without an error to return.** They give the same for every failure, on purpose or not. This hides a few that were worth a change.
- **Lists and maps.** An object that explains a failure does not decode into a list, and that is an error already.
- **Clients of others**, and wrappers around them. They may turn a bad status into an error.
- **A `RoundTrip` method of the project** that reads the status covers all calls of `Do`.
- **Responses that go anywhere else**, to another function or into a field. gokage does not follow them.
- **A comment** at the request or at the use of the body.
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).**

## When the finding is wrong

```go
//gokage:ignore unchecked-status <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file unchecked-status <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
