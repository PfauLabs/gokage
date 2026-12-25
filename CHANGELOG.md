# Changelog

All notable changes to `gokage` are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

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

[unreleased]: https://github.com/PfauLabs/gokage/compare/v0.1.2...HEAD
[0.1.2]: https://github.com/PfauLabs/gokage/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/PfauLabs/gokage/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/PfauLabs/gokage/compare/v0.1.0-rc.1...v0.1.0
[0.1.0-rc.1]: https://github.com/PfauLabs/gokage/releases/tag/v0.1.0-rc.1
