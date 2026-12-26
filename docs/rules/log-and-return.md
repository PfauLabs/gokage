# `log-and-return`

**Profile:** architecture · **Severity:** warning · **Category:** Error discipline

Reports functions that log an error and return it as well, when a caller logs what it got again. One failure shows up as two or more, often with different words, and people who read the log look for two causes.

## What it catches

A finding needs both places:

- a branch `if err != nil` that logs `err` and returns it, wrapped or as text, and
- a call further up that logs the error it got from this function, also through others in between. `log.Fatal` and the like count here.

Loggers are `log`, `log/slog`, `zap`, `zerolog`, `logrus`, `klog`, `logr`, `hclog`, `go-kit/log` and `charmbracelet/log` at the level of a warning or higher, and `fmt.Fprint*` to `os.Stderr`. One function is one finding. It lists the lines that log first and those that log again.

## Example

```go
func Read(name string) (string, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		slog.Error("read", "name", name, "err", err)
		return "", fmt.Errorf("read %s: %w", name, err)
	}
```

```text
warning[log-and-return]: `internal/notes.Read` logs the error of `os.ReadFile` and returns it, and `main.main` logs it again
  --> internal/notes/notes.go:14:2
   |
14 |     if err != nil {
   |     ^^^^^^^^^^^^^
   = evidence: `log/slog.Error` at internal/notes/notes.go:15:13 logs it first
   = evidence: `log/slog.Warn` at internal/notes/notes.go:19:12 logs it first
   = evidence: `log.Fatalf` at main.go:13:13 logs what `internal/notes.Read` returned
   = fix: in `internal/notes.Read`, return the error with what the log line says, using `fmt.Errorf` and `%w`, and leave the logging to `main.main`
   = legit if: the two logs have different readers; then add `//gokage:ignore log-and-return <reason>`
```

## How to fix

- Remove the inner log line. Put what it knew, such as the name of the file, into the returned error.
- Or handle the error where it is logged first, and do not return it.

## What is left alone and limits

- **One log line.** A function that logs and returns is fine as long as gokage sees nobody who logs the error again.
- **Levels below a warning** do not count on either side.
- **A caller that logs one error out of many.** A log line that runs only after `errors.Is(err, ErrX)` or a similar question had the answer yes is not used as proof.
- **Different readers.** A log line and what a command prints to `os.Stderr`.
- **A line that says how the code goes on,** such as "keeping the last text" or "using the defaults instead".
- **A caller further away** than three calls. The line that logs first knows more about the failure.
- **Examples.** An example logs the error of a library whose own log most programs never turn on.
- **Several tries.** When a loop calls the function again after it has failed, the function logs each try and the caller logs only that all have failed. A caller that logs inside of the loop repeats every line and is reported. A library that tries again, such as `wait.Poll`, is not known.
- **An error that is logged or returned.** After `log(err); err = nil` the return gives something else.
- **Unclear calls.** Each call between the two log lines must have one possible target. gokage follows a call through an interface with one implementation, and does not report one with two.
- **A comment** above, in or beside the inner branch.
- **Loggers of the project** count only after they are named under [`logging.loggers`](../configuration.md#models). A helper such as `s.fail(err)` that logs is not recognized.
- **Libraries that log what they get,** such as a web framework, are not known.
- **Long or unclear ways.** gokage follows errors through results, parameters, local variables and calls. It does not follow them through fields, channels, maps or lists, and it stops at a call through an interface or a function value that could run more than eight functions.
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).**

## When the finding is wrong

The two logs have different readers, such as an audit log and the output of a command.

```go
//gokage:ignore log-and-return <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file log-and-return <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
