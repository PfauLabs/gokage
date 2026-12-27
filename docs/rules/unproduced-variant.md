# `unproduced-variant`

**Profile:** architecture · **Severity:** warning · **Category:** Dead & hollow layers

Reports constants that code checks for and that nothing ever produces. The branch behind the check looks like a case that happens, and never runs.

## What it catches

A constant is reported when all of this is true:

- Its type is declared in the project.
- Production code compares something with it, with `==`, `<` and the like or in a `case`.
- No code uses it in any other way, tests included. The same goes for its other names, as in `const Done = job.Done`.
- Production code does use other constants of the type as values.

## Example

```go
const (
	Waiting State = iota // the zero value needs nobody to set it
	Running
	Paused // nobody pauses a job
	Done
```

```text
warning[unproduced-variant]: code checks for `internal/job.Paused`, but nothing ever has that value
  --> internal/job/job.go:16:2
   |
16 |     Paused // nobody pauses a job
   |     ^^^^^^
   = evidence: checked at internal/job/job.go:75:7
   = evidence: values of its type that the code uses: `internal/job.Done`, `internal/job.Running`
   = fix: delete the branches that handle `internal/job.Paused`, and write `_` in its place if the constants below must keep their values; or use it where the case arises
   = legit if: the code that produces it is about to come; then add `//gokage:ignore unproduced-variant <reason>`
```

## How to fix

Delete the constant with the branches that handle it. In a list that counts with `iota`, write `_` in its place if the constants below have to keep their values. If the case does arise, use the constant there.

## What is left alone and limits

- **Types whose values come from elsewhere**: a conversion such as `State(n)`, arithmetic, or `x++` anywhere in the project.
- **Types that a decoder may fill.** A type counts as filled if it is part of a value whose pointer becomes an `any`. That is a wide net, and it hides some real findings.
- **Types of settings:** a field has the type and a tag such as `yaml`, `toml`, `env` or `mapstructure`.
- **The zero value**, which appears without any code.
- **Constants that only `String` or a `Marshal` method of their type knows.** It puts all values into words, those included that are yet to come.
- **Lists of what is allowed.** `case A, B:` without code or with `return true`, and `return x == A || x == B`. No branch belongs to the constant there. This hides a few constants that are dead.
- **The ends of a range**, which the code only compares with `<` and the like, as in `tok > operatorBegin`.
- **Constants that nothing checks for either.** They are unused, and lists of constants are often complete on purpose.
- **Types with three or more values that nothing produces.** They list what there is outside, such as the kinds of files.
- **Types with no constant that production code uses as a value.** All their values come from outside, for example from an implementation of an interface in another repository.
- **Constants without a type of their own**, such as plain strings.
- **Public API**: exported names of packages that other modules can import, see [`[api] public`](../configuration.md#public-api).
- **Names in templates** and in files of other build configurations: a name that occurs there may have more users.
- **Generated files and [code of others](../rules.md#files-without-findings)**, and files for some systems only.

## When the finding is wrong

The code that produces the value is about to come. Say so:

```go
//gokage:ignore unproduced-variant <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file unproduced-variant <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
