# `inert-config-field`

**Profile:** architecture · **Severity:** warning · **Category:** Dead & hollow layers

Reports settings that a configuration file, the environment or a flag fills and that no production code reads. The user sets them, the program accepts them, and nothing happens.

## What it catches

- **Fields that a decoder fills**, with a tag such as `json`, `yaml`, `toml`, `env` or `mapstructure`. Types inside of the decoded type count too. The decoder may stand in a helper of the project that takes `any`.
- **Fields that a flag fills**, such as `flag.DurationVar(&o.wait, ...)` or the `Destination` of urfave/cli.
- **Flags without a field**: a variable that nobody looks at, or a name such as `cmd.Flags().Bool("urgent", ...)` that nobody asks for. It works for `flag`, pflag and cobra, urfave/cli and kingpin.
- **Settings with a name**, as viper keeps them after `SetDefault("ui.sound", ...)`, whose name stands nowhere else.

A field that only gets a default, or that only tests read, is reported. So is one whose value only goes to another field that nothing reads, and one that the code only looks at to set it again, as in `if c.Level == "" { c.Level = "info" }` or `c.Dir = filepath.Clean(c.Dir)`. If nothing reads a field that holds a whole struct, the fields of that struct are not reported one by one.

The libraries are listed in [`models/`](../../models). Formats like JSON are used for anything, so for `encoding/json` a type counts only if its name ends like configuration: `Config`, `Settings`, `Options`, `Opts`, `Preferences` and a few more.

## Example

```go
type Config struct {
	// Retries gets a default and is never looked at.
	Retries int `json:"retries"`
```

```text
warning[inert-config-field]: configuration field `internal/config.Config.Retries` is filled in but never read
  --> internal/config/config.go:20:2
   |
20 |     Retries int `json:"retries"`
   |     ^^^^^^^
   = evidence: `encoding/json.Unmarshal` fills it, and no production code reads it
   = evidence: only tests read it, 1 time
   = fix: read `internal/config.Config.Retries` where the setting should take effect, or delete the field and its documentation
   = legit if: `internal/config.Config.Retries` is accepted only so that older configurations keep working; then add `//gokage:ignore inert-config-field <reason>`
```

## How to fix

Read the setting where it should take effect. That is often what somebody meant to do. Or delete it, with the lines about it in the documentation and in example files. Two cases need care, and the finding says so:

- **Flags.** Without the flag, scripts that pass it fail. Once it has been released, mark it as deprecated first.
- **Strict decoders**, such as those with `KnownFields(true)` or `DisallowUnknownFields()`. Without the field, files that set it no longer load. Warn whoever sets it instead.

## What is left alone and limits

For fields:

- **Formats of other programs.** A type counts if it is named like configuration, or if the project has a say in the format: it gives a setting a value, writes the file, or decodes it strictly. A private type that the code only fills from JSON does not count, even with such a name: it reads the file of another program most of the time. A Compose file, a `package.json` or the metadata of another tool that the code only reads is left alone, and so is a format of your own where none of this is true.
- **Answers of servers**: the function that decodes a file format calls an HTTP client. For JSON the call may also stand in a function that it uses.
- **Fields of type `any` for a strict decoder.** They let a key pass that other code looks at.
- **Types that hold other data too.** If JSON from elsewhere fills a type that is not named like configuration, and the project writes it to a file such as YAML, the file only keeps what a server said.
- **Documents with `apiVersion` and `kind`**, unless the project has a say in them.
- **Files for other programs**: a comment says that the code leaves some fields alone, as in "other fields are tolerated". Or the code writes text with the key, such as `token: %s`, and does nothing else that makes the format its own.
- **Values that are used as a whole.** If the type is printed, compared, encoded as JSON or handed to code that gokage does not know, every field counts as read. A context that carries it, or a service that keeps it in a field, reads nothing. If the project writes it in a format for configuration, such as YAML, only a field with other values than fixed ones counts as read: it is a record for people.
- **Fields without a tag**, unless a flag fills them. JSON finds them by their names, gokage does not.
- **Fields tagged `-`** and `$schema`. When a field has several tags, only the first that gokage knows counts, with `json` before `yaml` and `toml`.
- **Settings that other code takes out of the data by their names**: with `all["page_size"]` from a map with values of any type, or with a struct written inside a function that has the same tag. A name of one word, such as `mode`, counts in a map only in the package of the field.
- **A second type for the same file.** If another decoded type shares at least half of the settings and reads this one, nothing is reported. Two unrelated types that happen to look alike can hide a dead setting this way.
- **Names in templates** and in files of other build configurations keep a field of the same name alive.
- **Public API** of a library, see [`[api] public`](../configuration.md#public-api).
- **Deprecated fields**, by a comment that starts a line with "Deprecated" or says that the field is deprecated.
- **Fields that wait for their code.** The comment of the field says "reserved for later" or "currently unused", or that of the type names a future module.
- **Old formats**: a package that says it contains a copy of an old version, as programs keep it to convert files, or a type whose comment speaks of the old style or format.
- **Commands of kong and go-flags**, which are fields with the tag `cmd` or `command`. The library runs them or one of the commands below.
- Decoding inside of a generic function of the project is not followed.

For flags and settings with a name:

- **Lookups without a constant name.** If the name is in a variable, as in `for _, name := range names`, the flags whose names the code around it mentions count as read. If it is computed in place, as in `GetBool(prefix + "x")`, or if all flags go to viper, with `BindPFlags` or with `BindPFlag` and a computed name, no flag of the library is reported. A flag without a variable also counts as read if some code gets the values of all flags, as in `f.Value.String()` in `Visit`.
- **The same flag on two commands.** With cobra, a flag is reported although another command asks for one of its name, if only that command gets to the code that asks. Persistent flags belong to the commands below as well, and are taken for read. For other libraries any lookup counts for all.
- **`for _, name := range c.FlagNames()`** and viper's `AllKeys` only go through what there is, for a log most of the time. They do not count, and the finding names the place.
- **Flags that admit it**: the description or the comment above says deprecated, no-op, ignored, accepted for symmetry or `(default)`, or the project calls `MarkDeprecated` or `MarkHidden`.
- **Fields for people**, such as `description`, `note`, `apiVersion`, `comment`, `copyright` and `author`, and maps that collect what is left of a file.
- **Flags for Git.** A command with the flag `status-fd` stands in for gpg, and Git calls it with `-bsau` and a few others, whether it needs them or not.
- **Flags for the default.** `--session` beside `--global`, when the function that asks for `--global` uses a constant `Session`. The flag says what happens anyway.
- **Required flags without a value.** To pass them is all it takes, as with `Required().Bool()` of kingpin.
- **Flags that exclude each other** with `MarkFlagsMutuallyExclusive`: they have that effect.
- A setting of viper counts as read if its name stands anywhere but in a map that the code only checks names against. `Unmarshal` and `AllSettings` read all settings.
- The names of environment variables in `os.Getenv` are read by nature.

Everywhere:

- **Generated files and [code of others](../rules.md#files-without-findings).**
- **A read is enough.** gokage does not check that the value has an effect. A setting that is only validated counts as read.
- A field that the code sets by itself, without a decoder or a flag, belongs to [`write-only-field`](write-only-field.md). No field gets a finding of both rules.

## When the finding is wrong

The setting is accepted only so that older configurations keep working, or a program in another language reads it:

```go
//gokage:ignore inert-config-field <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file inert-config-field <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
