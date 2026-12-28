# Changelog

All notable changes to `gokage` are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.7.0] - 2026-12-28

### Added

- `forgotten-rename`, an experimental rule, finds copied lines in which one name was not changed: a condition, a flag or a tag that uses the value of its neighbour.
- `phantom-command`, an experimental rule, finds commands in the README with a package or a make target that does not exist.
- `phantom-example` finds Go examples in the documentation that use a name or a package which the project does not have.
- `phantom-reference` finds comments that name a function, a type or a field of the project that does not exist, mostly after it was renamed.

### Changed

- Five more rules run by default, in the profile `architecture`: the new `phantom-example` and `phantom-reference`, and `never-matching-error`, `one-sided-context-key` and `phantom-setting`. On projects that they had not been tuned on, 28 of 31, 60 of 70, 50 of 57, 33 of 37 and 10 of 10 findings were right.
- `error-source-erasure` is `never-matching-error` now. It finds questions for an error that nothing returns, or that `==` cannot see because the error is always wrapped. It no longer reports `%v` in place of `%w`. Rename it in your configuration and comments.
- `phantom-setting` looks at variables only, no longer at flags in the documentation. It knows what a README, a build tool or the image of a database makes of a name.

### Fixed

- `never-registered` leaves alone what a comment has the registration of, commands whose help the code shows, and those that a comment calls unregistered.
- `one-sided-context-key` leaves keys alone that tests use on the missing side, that other modules can use, or whose code is in a comment.

### Removed

- Two experimental rules that were wrong too often on projects that they had not been tuned on: `single-impl-interface` (16 of 45 findings right when the judge asked for a reason in the code) and `swapped-arguments` (13 of 24). If your configuration names one of them, remove it, since gokage does not start with a rule that it does not know.
- The model `config.flag_namers`, which only the search for flags in the documentation used.

## [0.6.0] - 2026-12-28

### Added

- `gokage check --since origin/main` reports only the findings that a branch adds, also those in files that it did not touch. The GitHub Action has the input `since`.

## [0.5.0] - 2026-12-28

### Changed

- `false-success` runs by default now, in the profile `architecture`. On projects that it had not been tuned on, it was right in 25 of 30 findings.
- `swapped-arguments` also looks at named results, at what a function returns, at the columns of a query, and at the names in a log call or a format, as in `slog.Info("up", "host", port, "port", host)`. It knows more names of a value: `shop.ID` and `shop.GetID()` are a `shopID`. Questions such as `olderThan(want, have)` are left alone.

### Fixed

- `silent-error` missed a lost write of an empty file, `os.WriteFile(name, nil, 0o644)`, in functions that return nil.
- `false-success` knows that `continue` and `break` leave as `return` does.

### Removed

- `dropped-error` and `incomplete-copy`, two experimental rules. Less than half of their findings were right on projects that they had not been tuned on. If your configuration names one of them, remove it, since gokage does not start with a rule that it does not know. A `//gokage:ignore` comment for them gets a note.

## [0.4.1] - 2026-12-27

### Changed

- `unchecked-status`, `unfed-metric`, `unproduced-variant` and `untyped-json` run by default now, in the profile `architecture`. On projects that they had not been tuned on, they were right in 85 of 96 findings.

### Fixed

- `repeated-logic` crashed when two functions ended with the same long `if err != nil`, and with it the whole run.
- `inert-config-field` crashed on code that calls a method with the value as its first argument, as in `shape.Area(square{})`.
- gokage gave up on a project in which Go code makes a value of a type that is one of C, as in `type Uint128 C.uint128_t`.
- `untyped-json` leaves maps alone where a struct would lose something: the code asks whether a key is there, has tried a struct before, looks for one thing in several places or says that it is lenient. It follows maps inside of the map into functions now, so the list of keys is complete.
- Findings of `untyped-json` about equal code in one function had the same fingerprint, so a baseline took them for one.
- `unproduced-variant` leaves constants alone that only stand in a list of what is allowed, and types that `binary.Read` fills.
- `unchecked-status` does not report answers that go to `os.Stdout`, nor functions that have no error to return.
- `unfed-metric` reported metrics that are the key of a map, `never-registered` those that code registers by reflection, `phantom-setting` the variables of GitHub's runner, and `unproduced-variant` values that come from a configuration.

## [0.4.0] - 2026-12-27

### Added

- New experimental rule `one-sided-context-key`: values that the code asks a context for and nothing puts there, and values that it puts there and nothing asks for.
- New experimental rule `never-registered`: Prometheus metrics that the code updates and never registers, and cobra commands that it sets up and never adds.
- New rule `dead-channel`: channels in fields and variables that the code waits for and nothing sends on or closes, and channels that nothing receives from.
- New experimental rule `phantom-setting`: flags in the documentation and variables in `.env.example` that no code of the project or its dependencies knows.

### Changed

- `answers-twice`, `assertless-test`, `dead-channel` and `inert-config-field` run by default now, in the profile `architecture`. On projects that they had not been tuned on, they were right in 84 of 91 findings.
- `inert-config-field` finds settings that it took for read before: when a service keeps the configuration in a field, and when a context or `kong.Bind` carries it.
- `dropped-error` no longer reports `return nil` after a decoder. Four of five such findings were wrong. The key `errors.decoders` of the configuration is gone with that; remove it if you have set it.

### Fixed

- Types of internal packages that a public package hands on, as in `type Context = internal.Context`, count as public API. `unused-interface-method` and others reported them.
- Projects with a `default.pgo` beside a command had every package twice, and the findings changed from run to run.
- `inert-config-field` reported settings that work: those that other code takes out of the same file with `options["name"]` or a struct inside a function, flags that code asks for through an interface of the project, flags that go to viper one by one with a computed name, and groups of commands of kong and go-flags.
- `inert-config-field` reported fields that are no settings of the project: answers of servers, private types for the files of other programs, documents with `apiVersion` and `kind`, flags that Git gives to a program in the place of gpg, fields that only let a key pass a strict decoder, and flags that say they are ignored.
- Fewer wrong findings of `single-impl-interface`, `untyped-json`, `error-source-erasure`, `swapped-arguments`, `answers-twice`, `false-success`, `unproduced-variant`, `assertless-test`, `unfed-metric` and `printed-pointer`. The pages of the rules say what they leave alone now.

## [0.3.0] - 2026-12-26

### Added

- `false-success`, an experimental rule: code that drops the error of a write and then says that it has worked, as in `_ = session.Save(name, nil)` before "Session cleared."
- `printed-pointer` runs by default now. On projects that it had not seen, 14 of 14 findings were right.
- The key `values.callers` of the models lists functions of libraries that call methods by their names.

### Changed

- What `false-success` reports used to belong to `dropped-error`, and a suppression has to name the new rule.
- `assertless-test`, `inert-config-field`, `single-impl-interface` and `dropped-error` report fewer things that nobody would change. They stay experimental.

### Fixed

- `unwired-code` took methods for unused that a library calls by their names: `Run` and the hooks of kong commands, the methods that Wails binds, and those of a `net/rpc` service. `gokage fix` could delete them.
- `unwired-code` keeps the methods of a type that embeds one of a library and does what an interface of that library asks for, such as a schema of ent.
- gokage gave up on a project in which Go code uses a constant that is made from one of C, as in `const limit = C.LIMIT`.
- A file counts as code of others if the comment that names its source stands below the package clause.

## [0.2.0] - 2026-12-26

### Added

- `silent-error`, `log-and-return` and `stringly-matched-error` run by default now, and so does the new `unset-field`. On 90 projects that the rules had not seen, 146 of 157 of their findings were right.
- `unset-field`: struct fields that the code reads and nothing ever sets, such as a filter that no caller can fill.
- `dropped-error`, an experimental rule for the errors that the code drops for everybody to see, with `_ =` or `return nil`. They used to belong to `silent-error`.
- `unchecked-status`, an experimental rule: HTTP answers that the code saves or decodes without a look at the status.
- `answers-twice`, an experimental rule: HTTP handlers that go on after `http.Error` or `http.Redirect`.
- `incomplete-copy`, an experimental rule: `clone` and `Equal` functions that leave out a field.
- `unfed-metric`, an experimental rule: Prometheus metrics that are registered and never updated.
- `silent-error` finds errors of a `sync.Once` that only the first caller gets, results of gorm whose error nobody reads, `return tx.Rollback()` in place of the error that led there, and `return err` where `err` is always nil.

### Changed

- `silent-error` reports only what the code does not show, and far fewer findings of it are wrong. Suppressions for `_ = f()` have to name `dropped-error` now.
- The key `errors.rows` of the configuration is gone. gokage recognizes loops with an `Err` method by their type.
- `duplicate-body` wants seven lines for two copies in different packages that have nothing to do with each other: neither imports the other, and the comments differ.

### Fixed

- `inert-config-field` knows flags that a program finds in `os.Args` itself, as in `arg == "--lang"`, and lists with a `Set` method that a loop reads.
- `assertless-test` knows the assertions of goconvey and gomega, and tests that `t.Run` gets from a list.
- `mock-only-test` leaves out tests that build the project as a program, and tests about the layout of a type.
- `swapped-arguments` leaves out functions that turn something around on purpose, such as `deriveInverse`.
- `unproduced-variant` leaves out types with three or more values that nothing produces. They list what may come from outside.
- `log-and-return` leaves out errors that only an example logs again.
- `error-source-erasure` knows that `os.IsNotExist` looks into `*os.PathError` itself.
- `duplicate-body` and `repeated-logic` leave out code under `examples`.
- `duplicate-body` leaves out functions that exist once for each kind, such as `rubyComments` in `count_ruby.go`.
- `unwired-code` leaves out exported helpers with tests in a template that other projects start from.
- `inert-config-field` leaves out hidden flags, notes for people, and maps for the unknown keys of a file.
- `duplicate-body` leaves out the steps of a database migration.
- Files that are "based on" the code of another project count as code of others.

## [0.1.2] - 2026-12-25

### Added

- `printed-pointer`, a new experimental rule: pointers to a number, a text or a bool that a message shows as an address.
- `silent-error` finds errors that a deferred function stores in a variable nobody reads any more, `defer done(err)` before `err` has its value, and `Err()` calls that stand only inside of the loop.
- `error-source-erasure` finds `==`, type assertions and `os.IsNotExist` for an error that always arrives wrapped, and follows the questions of `os.IsNotExist` like those of `errors.Is`.
- `log-and-return` reads the messages of zerolog, `log.Warn().Msgf("%v", err)`.

### Changed

- `repeated-logic` finds blocks of 30 lines and more no matter how many variables they share with the code around them. The largest copies were the ones it kept quiet about.
- The note about public API says how many findings of `unwired-code` are left out, and names the first ones. It used to count only functions and types.
- Packages of a library that only tests import in the project itself are checked. gokage took them for test helpers.

### Fixed

- `silent-error` accepts a dropped error when the function cannot fail for the constant it gets.
- `unwired-code` keeps the marker methods of public types, which fit an interface that other modules may use.
- `inert-config-field` knows flags whose value is a map or a slice with a `Set` method.
- Files whose header calls them a copy of a file in `$GOROOT` count as code of others.
- `repeated-logic` leaves out the same lines in two cases of a type switch, where the variable has another type in each.
- `swapped-arguments` leaves out calls that turn a question about two values of one kind around.

## [0.1.1] - 2026-12-25

### Changed

- The GitHub Action is called `gokage-lint` in the Marketplace, where `gokage` is taken. Workflows keep using `PfauLabs/gokage`.

### Fixed

- `install.ps1` no longer replaces variables such as `%JAVA_HOME%` in the user's `PATH` with their current values ([#8](https://github.com/PfauLabs/gokage/issues/8)).

## [0.1.0] - 2026-12-25

### Changed

- gokage is faster and needs less memory, with the same findings. A run after an edit inside a function checks one package again, no matter how many import it. A run with nothing changed opens no source files.

### Fixed

- Two runs at the same time no longer fail on Windows when both write the same cache entry.
- `duplicate-body` suggests a directory such as `internal/ui` for shared code, where it used to say `internal/ui/internal`.
- `gokage fix` also formats files with Windows line endings (CRLF), and keeps the line endings ([#2](https://github.com/PfauLabs/gokage/issues/2)).
- An error in the `[models]` table names the line of `gokage.toml`.

## [0.1.0-rc.1] - 2026-12-25

### Added

- `gokage check` loads a whole module or `go.work` workspace, tests included, and reports what no single package shows.
- `gokage fix` deletes unused code, with the imports that only it needed, and keeps a fix only if the project still builds.
- `unwired-code` also finds types that code asks for and nobody makes, helpers for tests that no test uses, and methods whose interface the type does not fit as a whole. `duplicate-body` also finds long functions that differ only in literals or types, and `write-only-field` fields that nothing uses at all.
- Rules about needless abstractions and dead values: `unused-interface-method`, `invariant-argument`, `forwarding-wrapper`, `write-only-field` and the experimental `unproduced-variant`.
- Two rules about tests that prove nothing: `mock-only-test` and the experimental `assertless-test`.
- Exported names that other modules can import are left alone, and a note counts those without a use. `public = "none"` under `[api]` checks them, too.
- `inert-config-field` also finds flags and viper settings whose name nobody asks for, flags that fill a variable nobody reads, settings that are only copied to a field nobody reads or only set again, and settings that helpers of the project decode or that a default file contains. It leaves alone files that belong to another program, and says what breaks when a flag or a setting goes.
- `single-impl-interface` leaves interfaces alone whose comment says that another implementation is planned.

[unreleased]: https://github.com/PfauLabs/gokage/compare/v0.7.0...HEAD
[0.7.0]: https://github.com/PfauLabs/gokage/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/PfauLabs/gokage/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/PfauLabs/gokage/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/PfauLabs/gokage/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/PfauLabs/gokage/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/PfauLabs/gokage/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/PfauLabs/gokage/compare/v0.1.2...v0.2.0
[0.1.2]: https://github.com/PfauLabs/gokage/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/PfauLabs/gokage/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/PfauLabs/gokage/compare/v0.1.0-rc.1...v0.1.0
[0.1.0-rc.1]: https://github.com/PfauLabs/gokage/releases/tag/v0.1.0-rc.1
