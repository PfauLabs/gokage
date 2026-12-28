# `phantom-example`

**Profile:** architecture · **Severity:** warning · **Category:** Dead & hollow layers

Reports Go examples in the documentation that cannot compile, because they use a name or a package that the project does not have.

## Why

The README is the first code of a library that people copy. When a function gets another name, the compiler finds every call in the project and none in the documentation. Go tests examples in `_test.go` files, but nobody tests those in Markdown.

## What it catches

In the blocks of Markdown files with the language `go`:

- **Names:** `tide.NewClock("harbor")`, if the block imports the package `tide` of the project and that has no `NewClock`. A block without an import goes on with those of the one before.
- **Packages:** `import "example.com/ferry/weather"` for a module of the project without such a directory.

## Example

```text
warning[phantom-example]: the example uses `tide.NewClock`, which the package does not have
  --> README.md:14:11
   |
14 |     clock := tide.NewClock("harbor") // tide.Gone is only a remark
   |              ^^^^^^^^^^^^^
   = evidence: no file of `example.com/ferry/tide` declares the name
   = evidence: whoever copies the example gets code that does not compile
   = fix: show what the package has today, or bring the name back
   = legit if: the text is about another version; then add `<!-- gokage:ignore phantom-example <reason> -->`
```

## How to fix

Show what the package has today. An `Example` function in a test file is a better place for longer code: `go test` compiles it, and pkg.go.dev shows it.

## What is left alone and limits

- **Methods and fields:** `clock.Rise()` needs the type of `clock`, which the rule does not work out. Arguments are not checked either.
- **Packages of other modules**, and examples without any import of the package.
- **Variables with the name of a package**, as in `tide := tide.New()`. If the package `tide` has a type `Tide` with a field `Height`, `tide.Height` is left alone as well.
- **Several packages with one name:** if the block has no import of its own, a name that any of them has is enough.
- **Names that only another system has:** a declaration in any file of the package counts.
- **Names to replace,** such as `yourplugin` and `example.com/m/foo`.
- **Examples of how not to do it:** blocks with a remark such as `// Before` or `// Wrong`, or after a line with words such as old or deprecated.
- **Texts about code that the reader writes**, such as `creating-a-plugin.md`, `CONTRIBUTING.md` and `docs/development/`, and guides and tutorials.
- **Texts about another time**, such as changes, releases, migrations, plans, designs and reports, and copies of other projects.
- Files in `testdata`, `node_modules`, `vendor` and directories that start with a dot.

## When the finding is wrong

The text is about another version, or the example is not meant to compile.

```md
<!-- gokage:ignore phantom-example <reason> -->
```

The comment covers the next block of code. In Go the same comment is written as follows, and it does nothing for this rule, which reports no Go files:

```go
//gokage:ignore phantom-example <reason>
```

A comment without a reason does nothing, and gokage says so.
