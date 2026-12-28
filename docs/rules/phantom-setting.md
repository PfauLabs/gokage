# `phantom-setting`

**Profile:** architecture · **Severity:** warning · **Category:** Dead & hollow layers

Reports settings that only exist in files for people: variables in `.env.example` that no code knows. Somebody sets `JWT_SECRET`, believes that the server is protected, and nothing has ever read it.

It looks from the other side than [`inert-config-field`](inert-config-field.md), which finds settings that the code accepts and does not use. [`phantom-command`](phantom-command.md) does the same for commands in the documentation.

## What it catches

- **Variables in an example of an environment**: `NAME=` in `.env.example`, `.env.prod.sample`, `env.template`, `sample.env` and the like. No file of the project has the name, scripts, Compose files, workflows and code in other languages included, and neither has the Go code of a dependency.

The project has to know more than half of the variables in the file. Otherwise the file is an example for something else, as in a tool that reads such files.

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

- **Names that the code may put together**: `os.Getenv("FERRY_" + name)` keeps all variables with this beginning, and `os.Getenv(prefix + "_URL")` those with this end.
- **Variables that every job on GitHub has**, such as `GITHUB_SHA` and `RUNNER_OS`, and those that a base image reads, such as `LANG` and `PUID`, the libraries of OpenTelemetry or Grafana. The same goes for those that Compose, a build tool or the image of a database reads, such as `COMPOSE_PROJECT_NAME`, `NODE_ENV` and `MONGO_INITDB_ROOT_USERNAME`.
- **Names in another spelling.** An option `default-owner`, or a key `client_id` below the prefix `ferry`, becomes a variable in many projects. With viper's `AutomaticEnv`, envconfig and others, `port` is enough for `APP_PORT`.
- **Names that a README has.** A library may make them out of flags, and the README is where people find them.
- **Names that a configuration in the documentation gives**, as in `token_env: GITHUB_TOKEN`. The program looks up what it finds there.
- **Examples in directories for demonstrations and tests**, such as `demo/`, `assets/` and `e2e/`.
- **Packages of another language**: files below a directory with a `package.json`, a `pyproject.toml` or the like and no Go file.
- **Files for a deployment**, such as Compose files, Kubernetes manifests, Helm charts and Dockerfiles. The image that they start may belong to somebody else.
- **Variables in the documentation.** In real projects they belong to other programs more often than not.
- Files in `testdata`, `node_modules`, `vendor` and directories that start with a dot. The search for users looks into the YAML files of `testdata`, and into `.github`, `.gitlab`, `.circleci`, `.devcontainer` and `.docker` as well.

## When the finding is wrong

Another program reads the variable:

```sh
# gokage:ignore phantom-setting <reason>
```

The comment covers the next line. In Go the same comment is written as follows, and it does nothing for this rule, which reports no Go files:

```go
//gokage:ignore phantom-setting <reason>
```

A comment without a reason does nothing, and gokage says so.
