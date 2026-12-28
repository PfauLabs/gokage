# `never-registered`

**Profile:** experimental · **Severity:** warning · **Category:** Dead & hollow layers

Reports Prometheus metrics that the code updates and never registers, and cobra commands that it sets up and never adds to another command. Both look alive in the code: the metric counts and the command has its flags. But no scrape shows the one, and nobody can call the other.

Other linters see that the variable is used and are content. [`unfed-metric`](unfed-metric.md) finds the opposite, a metric that is registered and never updated.

## What it catches

- A package variable or a field with a counter, gauge, histogram or summary of `github.com/prometheus/client_golang`, or a vector of them. The code makes it with a function such as `prometheus.NewCounter` and calls `Inc`, `Observe` or `WithLabelValues`, and that is all.
- A package variable or a field with a `*cobra.Command` that the code fills in, gives flags or adds other commands to, and that is all.

If only tests register it, the finding says so.

## Example

```go
var refundCmd = &cobra.Command{Use: "refund", Run: refund}

func init() {
	rootCmd.AddCommand(sellCmd)
	refundCmd.MarkFlagRequired("item")
}
```

```text
warning[never-registered]: the code sets up the command `main.refundCmd`, but nothing adds it to another one or runs it
  --> main.go:22:2
   |
22 |     refundCmd = &cobra.Command{Use: "refund", Run: refund}
   |     ^^^^^^^^^
   = evidence: set up at main.go:29:2
   = evidence: nobody can call it
   = fix: add `main.refundCmd` with AddCommand, or delete it
   = legit if: the command is about to come; then add `//gokage:ignore never-registered <reason>`
```

## How to fix

Register the metric beside the others, or add the command to its parent. If nobody has missed it, delete it.

## What is left alone and limits

- **Values that go anywhere else:** to a function, into a list or a map, into another variable, out of a function. gokage does not follow them.
- **Fields of a struct that code may read as a whole**, such as with `reflect`: a loop over the fields can register them.
- **Values that come from elsewhere**, such as a parameter, `promauto` or a function of the project. Whoever made them may have registered them.
- **Values that a comment registers**, as in `// rootCmd.AddCommand(debugCmd)`: somebody has switched them off. A remark such as "stays unregistered for now" keeps all commands of its file.
- **Commands that the code runs itself** with `Execute` or `Run`, or whose help it shows, and metrics that it collects itself with `Collect` or `Write`.
- **Local variables.**
- **Values without any use.** [`unwired-code`](unwired-code.md) and [`write-only-field`](write-only-field.md) find most of those.
- **Embedded metrics.** They go with their struct.
- **Other libraries**, such as OpenTelemetry or urfave/cli.
- **A comment** that says that it is not used yet.
- **Public API**: exported names of packages that other modules can import, see [`[api] public`](../configuration.md#public-api).
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).**

## When the finding is wrong

The code that registers it is about to come:

```go
//gokage:ignore never-registered <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file never-registered <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
