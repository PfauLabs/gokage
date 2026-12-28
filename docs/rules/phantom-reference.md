# `phantom-reference`

**Profile:** architecture · **Severity:** warning · **Category:** Dead & hollow layers

Reports comments that name a function, a type or a field of the project that does not exist.

## Why

Code gets renamed, and the comments keep the old name. Whoever reads "see `Store.flushAll`" searches for something that is not there, and does not know whether the rest of the comment still holds. The compiler does not read comments, and `go doc` prints a link that leads nowhere as plain text.

## What it catches

- **Links:** `[Store.FindShip]` and `[CheckRole]`, if neither the package nor its imports have them.
- **Qualified names:** `auth.PermissionWrite` for a package of the project, and `Store.flushAll` for a type of the same package.
- **The first word of a comment:** `// findNewest gives ...` above `func newest`. This goes for functions, types and values that are not exported, and for fields. For exported names, `revive` and `staticcheck` have rules about the form of the comment.

In all cases no code of the project has the name: no Go file for any system, no text in the code, and no file in another language.

## Example

```go
// findNewest gives the last ship that came in.
func newest(ships []int) int { return ships[len(ships)-1] }
```

```text
warning[phantom-reference]: the comment of `newest` begins with `findNewest`, which does not exist
  --> main.go:20:4
   |
20 | // findNewest gives the last ship that came in.
   |    ^^^^^^^^^^
   = evidence: no code of the project has the name `findNewest`
   = fix: begin with `newest`, and check that the rest still holds
   = legit if: `findNewest` is a name from another program; then add `//gokage:ignore phantom-reference <reason>`
```

## How to fix

Write the name of what does the job today. If nothing does, delete the sentence.

## What is left alone and limits

- **Names that exist somewhere**, even if the comment means another place. `Client.Dial` is fine if only `Server` has a method `Dial`.
- **Remarks about another time or another program:** lines with words such as previously, replaces, removed, will, TODO, upstream or Python, and those next to them.
- **Code in comments** and examples that are indented.
- **Single words such as `[Store]`**, and first words such as `Reads`, which may be plain English. A name needs a capital letter inside, as `findNewest` has.
- **Titles** such as `// ForRange fields`, and links that the comment itself leads to a URL.
- **A comment for a group:** `// shipTint is ...` above `shipTintRed`, and `store.LimitReached` if several names begin with it.
- **Packages with the name of a library**, unless it is a link to an import of the file.
- **Names in plain text without a package or a type**, as in "called by startWorker()".
- Tests, generated files and [code of others](../rules.md#files-without-findings).

## When the finding is wrong

The name belongs to another program, such as the one that the code was modelled on.

```go
//gokage:ignore phantom-reference <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file phantom-reference <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
