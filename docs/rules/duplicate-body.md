# `duplicate-body`

**Profile:** architecture · **Severity:** warning · **Category:** Copies

Reports functions with the same signature and the same code, in one package or in several. A bug that is fixed in one copy stays in the others, and nobody can tell whether two copies differ on purpose.

## What it catches

Two bodies are the same when they do the same with the same things. The names of parameters and local variables do not count, nor does the name an import has in the file. Everything else does: the functions and fields that are used, literals, operators and the order of statements.

| Where the copies are | Expressions and statements | Of these, calls, branches and operators |
|---|---:|---:|
| Different packages | 12 | 2 |
| The same package | 16 | 3 |
| They are methods of several types | 30 | as above |
| A `switch` or another branch over 12 lines | 40 | 1 |

Shorter functions are not reported. A function with a single `return` or call is compared within its package only, unless it writes down another function over several lines, because an import costs more than the line.

Copies in up to five packages need five lines when no copy can serve the others as it is, because a new package or a new exported name for less costs more than it saves. Two copies need seven lines, unless one of the packages imports the other or the doc comments are the same: of shorter copies without such a tie two in five were worth a change. A copy can serve when it is exported and the other packages import its package directly. The shortest copy counts. If the copies as a whole are not worth a report, gokage looks at those that one copy can serve, and then at those within one package.

## Example

```go
// slug is a copy of text.Slug.
func slug(title string) string {
	title = strings.ToLower(strings.TrimSpace(title))
	return strings.ReplaceAll(title, " ", "-")
}
```

```text
warning[duplicate-body]: `internal/csvout.slug`, `internal/text.Slug` have the same signature and body
  --> internal/csvout/csvout.go:40:6
   |
40 | func slug(title string) string {
   |      ^^^^
   = evidence: here: `internal/csvout.slug`
   = evidence: internal/text/text.go:7:6: `internal/text.Slug`
   = fix: delete `internal/csvout.slug` and call `internal/text.Slug` instead (import `example.com/export/internal/text`)
   = legit if: the copies must be able to change apart, for example because each follows its own external format; then add `//gokage:ignore duplicate-body <reason>`
```

## How to fix

Keep one copy and call it from the other places. The finding names a copy when the other packages import its package already, so that nothing new depends on anything. If that copy is not exported, it says so, but it never asks to export a name from a public package. In all other cases move the code to a package that all of them can import. If the copies do what a function of the standard library does, and [`stdlib-reimplementation`](stdlib-reimplementation.md) knows their code, the finding names the call: delete all of them. For other short helpers that need nothing of the project, look there before you make a new home for them.

## What is left alone and limits

- Tests, generated files and [code of others](../rules.md#files-without-findings).
- Functions whose doc comment says that they are a copy on purpose, such as "copied from", "keep in sync with" or "a copy of `text.Slug`".
- A copy in a file that only some build configurations include, by a `//go:build` line or a name such as `open_linux.go`, and one in a file for all of them. Two copies in files of the first kind are reported.
- Commands below directories such as `scripts/`, `tools/`, `hack/`, `helpers/` or `examples/`. They often have to work on their own. Copies inside of one such command are reported.
- **Examples**, in a directory `example` or `examples`. Each has to be complete.
- **One for each kind:** functions such as `rubyComments` in `count_ruby.go` and `phpComments` in `count_php.go`, which are the same by chance.
- **Steps of a database migration**, in files below `migrations` with a number in their names.
- Packages of different versions, such as `api/v1` and `api/v2`. Each has to be able to stay as it is.
- Lists and tables without logic.
- Copies that were changed afterwards, even in one literal, belong to [`repeated-logic`](repeated-logic.md), as do methods of several types that use fields of the same names. Functions that do the same with parameters of different types are not found.

## When the finding is wrong

The copies must be able to change apart, for example because each follows its own external format:

```go
//gokage:ignore duplicate-body <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file duplicate-body <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
