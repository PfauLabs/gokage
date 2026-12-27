# `printed-pointer`

**Profile:** architecture · **Severity:** warning · **Category:** Calls

Reports pointers to a number, a text or a bool that end up in a message. `fmt` follows a pointer to a struct, and prints any other pointer as an address: `zone 0xc000014070 has no port`.

## What it catches

An argument of type `*string`, `*int`, `*bool` and the like, in a call that makes text of its arguments: `fmt.Sprintf`, `fmt.Errorf`, `log.Printf`, `errors.Wrapf` and more, listed in [`models/printing.toml`](../../models/printing.toml). Functions of the project count too, if they hand their `args ...any` on to such a call.

`go vet` reports `%s` with a pointer to a string. It accepts `%v` and `%d`, because an address is a number.

## Example

```go
type Zone struct {
	Name *string
	Port *int
}

func (z *Zone) Check() error {
	if z.Port == nil {
		return fmt.Errorf("zone %v has no port", z.Name)
	}
	return nil
}
```

```text
warning[printed-pointer]: `fmt.Errorf` prints the address in `z.Name` and not the value
  --> internal/report/report.go:28:44
   |
28 |         return fmt.Errorf("zone %v has no port", z.Name)
   |                                                  ^^^^^^
   = evidence: `z.Name` is a pointer to `string`, which comes out as 0xc000012345, or as <nil>
   = fix: check `z.Name` for nil, and pass `*z.Name`
   = legit if: the address is meant; then add `//gokage:ignore printed-pointer <reason>`
```

## How to fix

Print what the pointer points to. If it may be nil, ask for that first, or use a helper that gives a text for nil. The address changes with every run, so a message with one cannot be searched for, and a key made of one never matches.

## What is left alone and limits

- **`%p`, `%T` and `%x`**, which ask for the address or the type.
- **Types that say how they are printed**, with a method `String`, `Error` or `Format`. `fmt` calls it through the pointer as well.
- **Pointers to structs, slices and maps.** `fmt` prints `&{...}`.
- **Pointers that are nil there**, in the else branch of `if p != nil` and inside of `if p == nil`.
- **`&n` in a call**, which is there to be filled, as in `fmt.Sscan(text, &n)`.
- **Structured logs**, such as `slog.Info("zone", "name", z.Name)`. What becomes of the pointer depends on the handler.
- **Pointers inside of a struct** that is printed as a whole.
- **Functions behind an interface or a variable.** gokage does not look which one runs.
- **A comment** above or beside the call.
- Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).

## When the finding is wrong

The address is meant, for example to tell two values apart in a log for debugging. An ordinary comment that says so is enough, or write `%p`. The comment for gokage works too:

```go
//gokage:ignore printed-pointer <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file printed-pointer <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
