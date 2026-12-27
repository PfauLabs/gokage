# `phantom-setting`

**Profile:** experimental · **Severity:** warning · **Category:** Dead & hollow layers

Reports settings that only exist in files for people: a flag in the documentation or a variable in `.env.example` that no code knows. Somebody sets `JWT_SECRET`, believes that the server is protected, and nothing has ever read it.

It looks from the other side than [`inert-config-field`](inert-config-field.md), which finds settings that the code accepts and does not use.

## What it catches

- **Variables in an example of an environment**: `NAME=` in `.env.example`, `.env.prod.sample`, `env.template`, `sample.env` and the like. No file of the project has the name, scripts, Compose files, workflows and code in other languages included, and neither has the Go code of a dependency.
- **Flags in the documentation**: a line in a block of code in a Markdown file that calls a command of the project with `--name`, also as `go run ./cmd/name --flag` or over several lines with `\`. No Go file of the project has the name, except for tests, and none of a dependency that has to do with flags. Upper and lower case count, because the common libraries for flags tell them apart.

Each name is reported once, where it stands first.

## Example

```sh
# .env.example
FERRY_TOKEN=change-me
FERRY_SECRET=change-me
```

```text
warning[phantom-setting]: `.env.example` offers the variable `FERRY_SECRET`, which nothing reads
  --> .env.example:3:1
   |
 3 | FERRY_SECRET=change-me
   | ^^^^^^^^^^^^
   = evidence: no code, script or other file of the project has the name, and no dependency
   = fix: read `FERRY_SECRET` where it should take effect, or delete it from the example
   = legit if: another program reads `FERRY_SECRET` from this environment; then add `# gokage:ignore phantom-setting <reason>`
```

## How to fix

Find out what has become of the setting. If it has a new name, write that. If it is gone, delete the line. If the text describes what should be there, add it to the code.

## What is left alone and limits

- **Names that the code may put together**: `os.Getenv("FERRY_" + name)` keeps all variables with this beginning, and `"log-" + side`, `prefix + "dir"` and `"%s-dir"` do the same for flags. With `"%s-%s"`, all flags with a dash may be there.
- **Variables that every job on GitHub has**, such as `GITHUB_SHA` and `RUNNER_OS`.
- **Flags that are wrong on purpose** or stand for others, such as `--nope` and `--your-flags`, or with an answer such as "unknown flag" in the next line.
- **Names that a library makes up.** With viper's `AutomaticEnv`, envconfig and others the setting `port` may come from `APP_PORT`, and kong makes `--log-level` from a field `LogLevel`. If the project uses one of them, a name of that kind is enough.
- **Names in other files of the project.** A flag may come from a specification in JSON that is built into the command, or belong to a program in another language. Scripts and samples of a configuration do not count: they only use what they hope is there.
- **Packages of another language**: files below a directory with a `package.json`, a `pyproject.toml` or the like and no Go file.
- **Texts about another time**: files whose path speaks of changes, releases, versions, plans, designs, research, proposals, migrations and the like.
- **Commands with a name that says nothing**, such as `server`, `cli` or `app`, and flags with one dash.
- **Flags in running text and in tables.** In real projects they belong to other programs more often than not.
- **Variables in running text** and in the documentation. The same goes for them.
- **The right name on the wrong command.** The rule asks whether the project knows the name, not whether this command does.
- Files in `testdata`, `node_modules` and directories that start with a dot. The search for users looks into `.github`, `.gitlab`, `.circleci`, `.devcontainer` and `.docker` as well.

## When the finding is wrong

Another program reads the variable, or the text is about another version. In an example of an environment:

```sh
# gokage:ignore phantom-setting <reason>
```

The comment covers the next line. In Markdown it covers the next block of code:

```md
<!-- gokage:ignore phantom-setting <reason> -->
```

In Go the same comment is written as follows, and it does nothing for this rule, which reports no Go files:

```go
//gokage:ignore phantom-setting <reason>
```

A path can be left out for this rule alone with [`exclude_paths`](../configuration.md). A comment without a reason does nothing, and gokage says so.
