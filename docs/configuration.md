# Configuration and command line

gokage needs no configuration. To change what it does, put a `gokage.toml` at the root of the module, or beside `go.work` in a workspace. There is one file per run. A key that gokage does not know is an error, so a typing mistake does not go unnoticed. Flags on the command line win over the file.

## All keys

```toml
# Which rules run: a profile, or a list of them. "all" stands for every profile.
profile = ["slop", "architecture", "experimental"]
# only = ["unwired-code"]     # exactly these rules; not together with `profile`
ignore = ["duplicate-body"]   # never these

# No findings in these files.
exclude_paths = ["third_party/**", "examples/**"]

# Generated files without the usual "Code generated ... DO NOT EDIT." line.
generated = ["**/*_table.go"]

# Build tags.
tags = ["integration"]

[api]
# Which packages other repositories may import; see below.
public = "auto"

[rules.unwired-code]
enabled = true
exclude_paths = ["cmd/experiments/**"]

[models.errors]
harmless = ["example.com/app/metrics.Push"]
```

Paths are relative to the root and use `/` on every system. `*`, `?` and `[a-z]` match within one part of a path, `**` matches any number of parts. A pattern that matches a directory covers everything below it, so `examples` and `examples/**` mean the same.

`exclude_paths` hides findings, nothing else: code in these files still counts as a user of other code. `generated` does the same and also treats the files like generated ones, for example by not looking for copies in them.

## Which rules run

Without a choice, `slop` and `architecture` run. Rules of the profile `experimental` run only on request. [The rules page](rules.md) says which rule is in which profile. If no rule is left to run, gokage says so and exits with 2.

In this order:

1. `--only` on the command line runs exactly these rules. The file has no say.
2. Else the profiles of `--profile` make the start, else `only` or `profile` in the file, else the default.
3. `enabled` under `[rules.<rule>]` adds or removes a rule.
4. `ignore` in the file and `--ignore` remove rules.

`--ignore` works together with `--only`, too.

## Public API

Go does not say whether anybody imports a module, and code that looks unused may be what they need. With `public = "auto"`, the default, gokage leaves exported names alone in every package that other modules can import: one that is no command, is not below an `internal` directory, and whose module path begins with the name of a host, as in `example.com/shop`. A module called `shop` cannot be downloaded, so all of its code is checked.

If nobody imports your module, say so. gokage then finds more, and its own guess was wrong too often to make it for you: of 60 labelled findings about such names, 15 were wrong, and on projects it had never seen 10 of 12.

A note says how many findings of `unwired-code` that leaves out, and names the first few.

```toml
[api]
public = "none"   # nobody imports this module
```

```toml
[api]
public = "all"    # every package outside of internal/ and commands is public
```

```toml
[api]
public = ["client", "api/**"]   # these directories are public, the others are not
```

In a workspace, each module counts as a user of the others.

## Models

gokage has lists of library functions that matter to its rules: errors that nobody has to check, functions that read configuration, functions that log. They are in [`models/`](../models). The table `[models]` adds to them. It cannot remove anything.

```toml
[models.errors]
harmless = ["(*example.com/app/cache.Cache).Warm", "example.com/app/metrics.*"]
serious = ["example.com/app/ledger.Append"]

[models.config]
decoders = ["example.com/confkit.Load"]
```

Functions are written with their full import path, as in `os.Remove` or `(*bytes.Buffer).Write`. A method of your own project is written without the parentheses: `example.com/app/cache.Cache.Warm`. `*` stands for any text.

| Key | What it lists |
|---|---|
| `errors.harmless` | Functions whose error may be dropped |
| `errors.serious` | Functions that change something that lasts, so that even `_ = f()` needs a reason |
| `errors.ends` | `Err` methods of values whose loop method gives false after a failure, so that a question inside of the loop comes too soon |
| `errors.seldom` | Those of `errors.ends` that read files and pipes, which fail seldom |
| `errors.visible` | Functions that change something as well, but whose failure mostly shows up soon, such as `os.MkdirAll` |
| `errors.finishes` | Those of `errors.serious` that write the end of something when it is closed |
| `errors.holders` | Functions that return a value with the error in its field `Error`, as those of gorm that write |
| `errors.lists` | The same for functions that read rows; they count where the code works on the rows |
| `errors.counts` | The same for functions that read a number or a few values; they count where the code decides by them |
| `errors.single` | Functions that read the only row of an answer, and fail when there is none |
| `errors.prepares` | Those of `errors.serious` whose failure makes a later call with the same path or file fail too |
| `errors.wrappers` | Functions that return an error which holds the one they get |
| `errors.returns` | Errors that library functions are known to return: entries with `functions` and `errors` |
| `errors.same` | Two names of one error: the second name as the key, the first as the value |
| `logging.loggers` | Functions that tell somebody about the errors they get |
| `logging.quiet` | Functions that begin a chained log line at a level too low to count, such as `log.Debug` of zerolog |
| `logging.exits` | Functions that do so and end the process |
| `logging.writers` | Functions that count as loggers when they write to `os.Stderr` |
| `config.decoders` | Functions that fill a value from configuration |
| `config.formats` | Functions that fill a value from data of any kind; only types named like configuration count |
| `config.servers` | Functions that ask a server, whose answer in one of `config.formats` or `config.documents` is no configuration |
| `config.flags` | Functions that store a flag through a pointer |
| `config.documents` | Those of `config.decoders` that read a file which may belong to another program |
| `config.strict` | Functions that make a decoder refuse unknown keys |
| `config.encoders` | Functions that write a value in a format for configuration |
| `config.shapes` | Functions that look at the fields of a type and not at the values in them |
| `config.gpg_marks` | Flags that only a program in the place of gpg has |
| `config.gpg_flags` | Flags that Git gives to such a program |
| `config.named` | Functions and types that declare a flag by its name |
| `config.lookups` | Functions and fields with which code asks for a flag by its name |
| `config.sweeps` | Functions that bring all flags to code that finds them by other names |
| `config.env_sweeps` | Functions that find a setting such as `port` in a variable with a longer name, such as `APP_PORT` |
| `config.flag_namers` | Functions that name a flag after a field, such as `log-level` after `LogLevel` |
| `config.binders` | Functions that give a flag to code that asks for it by the name in the call |
| `config.values` | Fields that hold the value of a flag, whichever it is |
| `config.builtin` | Names of flags that a library looks at itself |
| `config.commands` | Methods that give the flags of one command, which no other command has |
| `config.deprecations` | Functions that mark a flag as deprecated, by its name |
| `config.settings` | Functions that declare a setting by its name |
| `config.setting_lookups` | Functions that read a setting by its name |
| `config.setting_sweeps` | Functions that bring all settings to code that finds them by other names |
| `http.errors` | Functions that answer an HTTP request with a failure or a redirect |
| `http.answers` | Functions that answer an HTTP request with anything |
| `values.carriers` | Functions and generic types that take any value and neither read nor compare what is in it |
| `values.messages` | Interfaces without methods whose values a library only hands from one part of the project to another |
| `values.callers` | Functions that call methods of a value by their names, and of what it holds: entries with `functions` and `methods` |
| `decoding.maps` | Functions that fill a `map[string]any` from data in a format such as JSON |
| `printing.printers` | Functions that make text of their arguments in the way of `fmt` |
| `stdlib.helpers` | Bodies of helpers that a library has already: entries with `call`, `go`, `takes`, `gives` and `code`, and `slight` if the code is as clear as the call, as in [`models/stdlib.toml`](../models/stdlib.toml) |
| `stdlib.exact` | Types of which two equal values are the same value, unlike floats |
| `tests.neutral` | Functions that get a test and cannot make it fail |
| `tests.failing` | Functions that fail the test that runs without getting it, such as those of goconvey |
| `tests.outside` | Functions with which a test looks at files, processes or types |
| `tests.registers` | Functions with which a package tells a library about itself, such as `sql.Register` |

## Suppressions

```go
//gokage:ignore silent-error the next backup writes the file again
os.WriteFile("state", nil, 0o600)

os.Rename("state", "state.old") //gokage:ignore silent-error the old state is optional

// restore is called by a plugin.
//
//gokage:ignore unwired-code the plugin looks it up by name
func restore() {
```

- There is no space after `//`. In this form Go takes the comment for a directive, and `go doc` does not show it.
- The rule comes first, or several with commas: `//gokage:ignore unwired-code,silent-error <reason>`.
- The rest is the reason. Without one the comment does nothing.
- On a line of its own the comment covers the next line of code. In a doc comment it covers the whole declaration, with the body of a function. At the end of a line it covers that line.
- `//gokage:ignore-file <rule> <reason>` anywhere in a file covers the file.
- [`phantom-setting`](rules/phantom-setting.md) reports files that are not Go. They take the comment as `# gokage:ignore ...` or `<!-- gokage:ignore ... -->`.

A comment that does not work gets a note: one without a reason, with an unknown rule, in the wrong form, or one that no longer silences anything.

```text
note: unused `//gokage:ignore silent-error`: nothing here is reported any more; remove it
  --> main.go:21:2
```

Notes do not change the exit code.

## Only new findings

`--since` leaves out the findings that the project had before a branch or a change:

```bash
gokage check . --since origin/main   # what this branch adds
gokage check . --since HEAD          # what the uncommitted changes add
```

gokage checks the whole project a second time as it was, in a temporary directory, and hides the findings of that run. A comparison of changed lines would miss code that a change somewhere else leaves unused. The second run takes what did not change from the cache.

- The older state is the commit where `HEAD` left the history of the revision, so later commits on `origin/main` do not matter.
- Both runs use the `gokage.toml` of today. Turning a rule on brings no old findings.
- A finding is known by the rule and the names of the code, as in a baseline. Renaming the code makes it new.
- Files that git ignores, such as generated code, are taken as they are today.
- The older state has to compile too.

In GitHub Actions, `actions/checkout` fetches a single commit. For a pull request, two are enough:

```yaml
- uses: actions/checkout@v7
  with:
    fetch-depth: 2
- uses: PfauLabs/gokage@main
  with:
    since: HEAD^
```

## Baselines

A baseline does the same with a file in place of the git history:

```bash
gokage check . --profile all --write-baseline gokage-baseline.json
gokage check . --profile all --baseline gokage-baseline.json
```

The first command records the findings and exits with 0. The second hides those that are recorded. An entry holds the rule and the names of the code, no line numbers, so edits elsewhere in a file do not bring a finding back. Renaming the code does.

## Command line

```text
gokage [check] [<directory>] [options]
gokage fix [<directory>] [options] [--dry-run] [--allow-dirty]
```

gokage always checks the whole module or workspace around the directory.

| Option | What it does |
|---|---|
| `--profile <profiles>` | `slop`, `architecture`, `experimental` or `all`; repeat it or separate with commas |
| `--only <rules>` | Run exactly these rules |
| `--ignore <rules>` | Skip these rules |
| `--since <revision>` | Report only what is new since the branch left the git revision |
| `--baseline <file>` | Hide the findings recorded in the file |
| `--write-baseline <file>` | Record the findings in the file and exit with 0 |
| `--format <format>` | `text` (default), `json` or `sarif` |
| `--json` | The same as `--format json` |
| `--color <when>` | `auto` (default), `always` or `never`; `auto` means on a terminal, unless `NO_COLOR` is set |
| `--tags <tags>` | Build tags, in place of `tags` in the file |
| `-h`, `--help` | Show the help text |
| `-V`, `--version` | Show the version |

A run looks at one build configuration and names it on standard error, as in `gokage: checked linux/amd64, tags: integration`. The environment decides about the system:

```bash
GOOS=windows gokage check . --only unwired-code
```

The project has to compile, tests included. If it does not, gokage prints the errors and no findings.

Results are kept in the cache directory of the user, or in `$GOKAGE_CACHE`. It is safe to delete.

### `gokage fix`

`gokage fix` makes the changes that need no judgement and leaves the rest. It selects rules like `gokage check`.

- `--dry-run` says what would change and writes nothing.
- `--allow-dirty` works on a tree with uncommitted changes. Without it, gokage refuses, because you could not tell its changes from yours.

A change stays only if the project compiles with it. Before it writes, gokage runs `go build` and `go vet` on the result. If a file changed in the meantime, it writes nothing.

### Exit codes

| Code | `gokage check` | `gokage fix` |
|---:|---|---|
| 0 | No findings, or a baseline was written | Done, also when findings are left |
| 1 | Findings | Not used |
| 2 | gokage could not do its work: the project does not compile, or the configuration or the command line is wrong | The same, or the tree has uncommitted changes |
