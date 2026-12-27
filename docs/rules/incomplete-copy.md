# `incomplete-copy`

**Profile:** experimental · **Severity:** warning · **Category:** Copies

Reports functions that copy or compare a struct field by field and leave a field out. Mostly the field came later, and nobody thought of the function. The copy then behaves differently in one point, and nothing says so.

## What it catches

A function whose name starts with `clone`, `copy` or `duplicate`, or whose name is `equal` or `equals`, when

- it takes a value of a struct of the project with five fields or more and gives back another one, or compares two of them,
- it names at least four fields and leaves out one or two,
- and other production code sets such a field and reads it.

## Example

```go
func (c *config) clone() *config {
	return &config{
		name:   c.name,
		level:  c.level,
		fields: slices.Clone(c.fields),
		skip:   slices.Clone(c.skip),
		unused: c.unused,
	}
}
```

```text
warning[incomplete-copy]: `main.config.clone` copies all fields of `main.config` but `trace`
  --> main.go:19:18
   |
19 | func (c *config) clone() *config {
   |                  ^^^^^
   = evidence: it names 5 fields one by one
   = evidence: `trace` is set at main.go:43:4 and read at main.go:35:7
   = fix: handle `trace` in `main.config.clone`
   = legit if: the copy must leave it out; then name the field in a comment in the function; then add `//gokage:ignore incomplete-copy <reason>`
```

## How to fix

Add the field. A copy that starts with `d := *c` cannot forget one, and has to look only at the slices, maps and pointers. If the field must stay behind, name it in a comment in the function. That ends the finding too.

## What is left alone and limits

- **A struct that is handled as a whole** as well: `*c`, a call that gets it, or a method of its own.
- **Structs with a lock, a channel or an embedded field** among those that are left out.
- **A caller that sets the field** after the copy.
- **Copies for something**, such as `cloneForRange`.
- **A field with the same name that two such functions leave out,** as when all copies drop a cache.
- **Comparisons:** a `time.Time`, and fields called ID, name or hash. **Copies:** fields called ID or password.
- **What a test knows.** A test that calls the function and names the field.
- **Caches.** A field that is not exported and that only methods of the struct set, which read it as well.
- **A name that the function mentions,** as in `case KindReminder: return false` for the field `Reminder`, or `copyUnused` for `used`.
- **Loggers,** and for comparisons fields that hold a function.
- **A comment at the function** that says that something is missing, with a word such as excluding, except or omits.
- **Merging and resetting.** Of such findings in real projects 1 of 13 was right: a reset keeps settings, and a merge has reasons.
- **What the callers know.** The field may be zero wherever the function is called. gokage does not see that, and these are most of the findings that are wrong.
- **Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).**

## When the finding is wrong

```go
//gokage:ignore incomplete-copy <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file incomplete-copy <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
