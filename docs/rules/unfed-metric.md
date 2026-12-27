# `unfed-metric`

**Profile:** architecture · **Severity:** warning · **Category:** Dead & hollow layers

Reports Prometheus metrics that the code makes and registers and never updates. They show up in every scrape and stay at zero, so a graph looks calm and an alert never fires.

## What it catches

A package variable or a field with a counter, gauge, histogram or summary of `github.com/prometheus/client_golang`, or a vector of them, when all that the code does with it is one of these:

- make it and pass it to `Register` or `MustRegister`,
- put it into a list of collectors,
- call its `Describe` or `Collect`.

Other linters see a use in the registration and are content.

## Example

```go
var (
	placed = prometheus.NewCounter(prometheus.CounterOpts{Name: "orders_placed_total"})
	failed = prometheus.NewCounter(prometheus.CounterOpts{Name: "orders_failed_total"})
```

```text
warning[unfed-metric]: the metric `main.failed` is registered, but nothing ever updates it
  --> main.go:10:2
   |
10 |     failed = prometheus.NewCounter(prometheus.CounterOpts{Name: "orders_failed_total"})
   |     ^^^^^^
   = evidence: registered at main.go:29:34
   = evidence: it stays at zero or is missing for good, and so does every graph and alert on it
   = fix: update `main.failed` where the thing happens that it counts, or delete it
   = legit if: the code that updates it is about to come; then add `//gokage:ignore unfed-metric <reason>`
```

## How to fix

Update the metric where the thing happens that it counts. If nobody needs it, delete it, and look for the graphs and alerts that ask for it.

## What is left alone and limits

- **Metrics that go anywhere else:** to a function, into a map as a value or a key, into another variable, out of a function. gokage does not follow them.
- **Metrics that come from a parameter or another variable.** Whoever made them may update them as well.
- **Metrics with a function**, such as `NewGaugeFunc`. They get their value from it.
- **Metrics that nobody registers.** [`never-registered`](never-registered.md) finds those that the code updates, [`unwired-code`](unwired-code.md) and [`write-only-field`](write-only-field.md) most of the others.
- **Other libraries**, such as OpenTelemetry.
- **A comment** that says that the metric is not used yet.
- **Public API**: exported names of packages that other modules can import, see [`[api] public`](../configuration.md#public-api).
- **Generated files and [code of others](../rules.md#files-without-findings).**

## When the finding is wrong

```go
//gokage:ignore unfed-metric <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file unfed-metric <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
