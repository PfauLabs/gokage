# Changelog

All notable changes to `gokage` are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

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

[unreleased]: https://github.com/PfauLabs/gokage/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/PfauLabs/gokage/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/PfauLabs/gokage/compare/v0.1.0-rc.1...v0.1.0
[0.1.0-rc.1]: https://github.com/PfauLabs/gokage/releases/tag/v0.1.0-rc.1
