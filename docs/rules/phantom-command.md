# `phantom-command`

**Profile:** experimental · **Severity:** warning · **Category:** Dead & hollow layers

Reports commands in the README that cannot work, because the package or the target is not there. The package has moved, the target is gone, and the text still tells everybody to use it.

## What it catches

In the blocks of the `README.md` at the root of the project, for a shell or without a language:

- **Packages:** `go run ./cmd/ferry`, `go test ./quay` or `go install example.com/ferry/cmd/dock@latest` for a path that is not there, and `go install` or `go run` for a package that is no command.
- **Targets:** `make release`, if no makefile of the project has it.

Each name is reported once, where it stands first.

## Example

```sh
go run ./cmd/ferry --from .      # moved to the root long ago
```

```text
warning[phantom-command]: the documentation says `go run ./cmd/ferry`, and there is no such command
  --> README.md:7:8
   |
 7 | go run ./cmd/ferry --from .      # moved to the root long ago
   |        ^^^^^^^^^^^
   = evidence: the command ends with an error for everybody who follows the text
   = fix: write the path that the package has today, or delete the example
   = legit if: the package comes from somewhere else; then add `<!-- gokage:ignore phantom-command <reason> -->`
```

## How to fix

Find out what has become of it. If it has a new name, write that. If it is gone, delete the line. If the text describes what should be there, add it.

## What is left alone and limits

- **All other files**, such as `CONTRIBUTING.md`, `AGENTS.md` and `docs/`. There a command often belongs to a part of the project, to a plan or to another repository: on projects that the rule had not been tuned on, 45 of 97 findings in such files were right, and 37 of 42 in a README.
- **Flags and subcommands of the project's own commands.** The rule looked at them for a while. Too often a wrapper gave them on to another program, or a library made up the names.
- **Commands for another repository**, after a line such as "In the Harbor checkout", and blocks that show a makefile.
- **Paths after a `cd`**, and names such as `./cmd/yourapp` and `./internal/package`: they mean the project of the reader. The same goes for `go test -run TestName`.
- **Paths that a build makes**, below `build/`, `dist/`, `bin/` and the like.
- **Targets of makefiles that include others** or have patterns.
- **Lines with a remark such as `# planned`** or "if you add this".
- **Texts about another time**: files whose name speaks of changes, releases, versions, plans, designs, migrations and the like, and those that call themselves outdated, done or a draft at the top.
- **Commands in running text and in tables.**
- **What `@latest` still has:** the last release may have a command that is gone from the main branch.

## When the finding is wrong

The text is about another version, or about a program with the same name:

```md
<!-- gokage:ignore phantom-command <reason> -->
```

The comment covers the next block of code. In Go the same comment is written as follows, and it does nothing for this rule, which reports no Go files:

```go
//gokage:ignore phantom-command <reason>
```

A comment without a reason does nothing, and gokage says so.
