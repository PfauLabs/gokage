# `forgotten-rename`

**Profile:** experimental · **Severity:** warning · **Category:** Calls

Reports copied lines in which one name was not changed. Somebody copies the lines for one setting, changes the first name and forgets the second one. The types fit, so the compiler is content.

## What it catches

- **Conditions:** `if o.Material != nil { f.Material = o.Colors }` beside the same for `Colors`. A getter such as `o.GetColors()` counts as `o.Colors`.
- **Flags:** `StringVar(&o.host, "port", ...)` beside `StringVar(&o.host, "host", ...)`, if there is an `o.port` that no flag sets.
- **Tags:** `yaml:"allowed"` at the field `Excluded`, beside the same at `Allowed`. `go vet` looks at those for json and xml. Tags such as `example` and `description` do not name anything.

## Example

```go
if o.Colors != nil {
	f.Colors = o.Colors
}
if o.Material != nil {
	f.Material = o.Colors
}
```

```text
warning[forgotten-rename]: the code asks for `Material` and then uses `o.Colors`, like its neighbour
  --> main.go:23:2
   |
23 |     if o.Material != nil {
   |     ^^^^^^^^^^^^^^^^^^^^^^
   = evidence: `o.Colors` has its own place at main.go:20:2
   = evidence: there is `o.Material` of the same type, and nothing here uses it
   = fix: write `o.Material`
   = legit if: both are meant to have the same value; then add `//gokage:ignore forgotten-rename <reason>`
```

## How to fix

Write the value that has the name of the place. If both are meant to be equal, say so in a comment.

## What is left alone and limits

- **Fields, arguments and setters**, as in `Frame{BuyFee: p.BuyFee, SellFee: p.BuyFee}`. The rule looked at them for a while and found real mistakes, but on projects that it had not been tuned on only 10 of 53 such findings were right. One value often stands in for another on purpose.
- **Names of which one contains the other**, such as `RawBody` and `Body`.
- **A condition whose own value lacks what the code takes out of the other one**: `if s.Star != nil { name = s.Role.Name }`, if a star has no name.
- **Conditions with more than one statement** or with an `else`.
- **Second names of a flag**, as in `StringVar(&host, "addr", ...)` without a variable `addr`.
- **A comment** above or beside the line.
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).**

## When the finding is wrong

Both are meant to have the same value. An ordinary comment that says so is enough. The comment for gokage works too:

```go
//gokage:ignore forgotten-rename <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file forgotten-rename <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
