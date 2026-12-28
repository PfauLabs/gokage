# Corpus

How precise the rules are, measured on real projects. `labels.tsv` holds the judgements for the corpus, `labels-heldout.tsv` those for held-out repositories, and `internal/fixtures/labels_test.go` keeps a rule out of the `slop` and `architecture` profiles until they are good enough.

```sh
go build -o /tmp/gokage .
scripts/corpus/run.py --gokage /tmp/gokage --skip kubernetes   # results/corpus.md and results/raw/
scripts/corpus/precision.py                                    # moves stale labels, writes results/precision.md
scripts/corpus/precision.py --unlabelled silent-error --total 48 --per-repo 8
```

For a change to a rule, these 28 are enough. They take 400 MB, and most rules have labels in them. All others are fetched again when a run names them.

```sh
scripts/corpus/run.py --gokage /tmp/gokage clickhouse-go comanda config-file-validator drip etcd flyctl go-sdk go-starter goploy goshop guild helm-ai-kernel immudb jet k9s late-cli mariadb-operator miniflux minisql nats-server revyl-cli server tgpt trvl upbrr wakapi yq zero
```

The last command prints rows for `labels.tsv`. Use one build for a whole round of labels: a rebuilt binary can change fingerprints under your hands.

## Labels

- **TP**: a maintainer would accept a change that addresses the finding.
- **FP**: the finding is wrong about the code, or right and not worth changing there.
- **unsure**: the rest. It does not count.

Read the code, look for other uses (other build tags, nested modules, templates, tests of other packages, comments that explain the code) and try to prove the finding wrong before you call it TP. The note names the place that decides it, as `file:line`, and the reason.

The samples follow the hash of the fingerprint, with at most 8 findings of a rule from one repository. So a precision here is an average over projects; a rule that is bad on one large project is worse there.

## Held-out repositories

Run them only with a frozen build, with `--set heldout`. `labels-heldout.tsv` has the result of the last such check of each rule, with the commit of the build. precision.py never changes it, so a rule that is fixed after somebody has seen its findings there keeps its old number until the next check. When a rule is checked again, its rows from the check before move to `labels.tsv`.

A repository is used up for a rule once somebody has changed the rule after seeing its findings there. When that is so for the rules at hand, move the repository to `corpus` and choose a new one.

The first four sets were chosen on 2026-12-25, before gokage had run on any of their code. They are used up and belong to `corpus` now. Requirements: not in the corpus, not by the authors of a project in the manifest, commits within the last three months, builds with Go 1.27.5 on macOS, and different kinds of code. Repositories count as written largely by agents if they have a `CLAUDE.md` and more than half of their last 100 commits name an agent as co-author.

### Eleventh set

Chosen on 2026-12-28 for the experimental rules, old and new, from the same kind of search as the tenth set. No project had been in an earlier set. The projects of the fourth group are also in the fifth, for other rules. An earlier build had read some of the fifth and sixth, and nobody had looked at what it found.

| group | read | without a module at the root | could not be read | build | judged |
| --- | ---: | ---: | ---: | --- | ---: |
| first | 1,143 | 175 | 185 | c1cbaf2 | 179 findings |
| second | 958 | 170 | 217 | 6e9a85b | 113 findings |
| third | 1,395 | 234 | 212 | e2374b3 | 180 findings |
| fourth, for `phantom-reference` | 149 | | 1 | f287fc3 | 70 findings |
| fifth | 695 | | 39 | 0485954 | 67 findings |
| sixth | 719 | 60 | 93 | 3c6c224 | 112 findings, some of them left over from the fifth |

At most 3 findings of a rule from one project were judged. The rules were changed after the first, second, third and fifth group. The last one counts, with these exceptions, which were settled before anybody had read a finding of it:

- Nothing about `never-matching-error` and `one-sided-context-key` changed after e2374b3, so the third, fifth and sixth group count together. The same goes for `phantom-command` after 0485954. Their labels have the build 3c6c224, which finds the same on the projects of the earlier groups.
- `phantom-reference` had a group of its own.

The third group was stopped early, and the findings that came after its sample was taken were not judged. The manifest has only the projects with a judged finding.

### Tenth set

Chosen on 2026-12-28 for `swapped-arguments`, from the same kind of search as the ninth set. No owner has a project in the manifest or in an earlier set. `held-out` counts only the second group, because the rule was changed after the first one.

| group | stars | read | without a module at the root | could not be read | build | judged |
| --- | --- | ---: | ---: | ---: | --- | ---: |
| first | 60 or more | 634 | 50 | 98 | b58b9d2 | 11 findings |
| second | 15 to 59 | 1,238 | 141 | 119 | 25a764d | 9 findings |

It was settled before the first group ran that the rule needs ten findings and 80 % of them right. Before that, it was tuned on the 37 projects with labels of the rule and on 396 that the ninth set had left over; those gave one finding. The manifest has only the projects with a judged finding.

### Ninth set

Chosen on 2026-12-27 for the experimental rules that lacked findings. A hash put 1,691 projects from searches of GitHub in order: topics such as APIs, databases, bots, self-hosted software, security and game servers, a push since 2026-10-20 and at least 60 stars. No owner has a project in the manifest or in an earlier set. The first 1,200 were fetched, 139 had no module at their root and 118 could not be read, most of them because they do not build on macOS or lack generated code. The other 943 ran with the build of 089a455.

At most 4 findings of a rule from one project were judged, 126 in all. Before that, the rules were tuned on the 144 projects that had labels of `false-success`, `swapped-arguments`, `incomplete-copy` or `dropped-error`. The manifest has only the projects with a judged finding.

### Eighth set

Chosen on 2026-12-27 for the rules that lacked findings. A hash put 1,050 projects from searches of GitHub in order: 42 topics around metrics, command lines, HTTP clients and servers, a push since 2026-10-20 and at least 60 stars. No owner has a project in the manifest or in an earlier set.

| group | read | which | build | judged |
| --- | ---: | --- | --- | ---: |
| first | 441 | all that import the client of Prometheus, and the first 230 of the others | 38bf4d5 | 124 findings |
| second | 346 | the rest, if they use an HTTP client | 579dee7 | 63 findings |

- 80 more could not be read. Most of them do not build on macOS or lack generated code.
- Before that, `untyped-json`, `unproduced-variant` and `unchecked-status` were tuned on the 143 projects that had labels of the seven rules.
- The rules were changed after the first group. What each group gave is in [benchmarks.md](../../docs/benchmarks.md#precision).
- The manifest has only the projects with a judged finding.
- Two projects made gokage crash, and one with types of C could not be read. All three are fixed after 38bf4d5.

### Seventh set

Chosen on 2026-12-27. Again a hash picked the projects from searches of GitHub, with other topics than before, a push within the last ten weeks, and at least 100 stars (150 in the first group). No owner of an earlier project is in it. Projects without a module at their root were left out, and those that do not build on macOS could not be read.

| group | read | build | judged |
| --- | ---: | --- | --- |
| first | 203 | 81d0115 for `inert-config-field`, 6b87883 for the others | 215 findings |
| second | 232 | 0255717 | 168 findings |
| third | 355 | a63558e | 180 findings |

- Before that, the rules were tuned on 304 projects of the same kind. Their labels are in `labels.tsv`, like those of the first group. Two parts of them were closed for `inert-config-field` at first, and it was right in 14 of 24 findings (0f9165e) and in 21 of 45 (4203f46).
- The rules were changed after each group. `labels-heldout.tsv` has the second group for `assertless-test` and `inert-config-field`, and the third for all others.
- `dead-channel` was written after the first group. Its code did not change between the other two, and it counts for a63558e with both.
- `one-sided-context-key` was written after the second group and has the third only.
- At most 4 findings of a rule from one project were judged. Each judge got a file of claims without a word about the rules or about what others had said.
- The kind is `application` if there is a command outside of examples and tools. Nobody has counted commits by agents.

What the groups gave for the rules that were changed after them:

| rule | first group | second group |
| --- | ---: | ---: |
| inert-config-field | 26 of 44 | |
| assertless-test | 25 of 45 | |
| single-impl-interface | 25 of 34 | 19 of 24 |
| untyped-json | 14 of 20 | 11 of 11 |
| phantom-setting | 2 of 12 | 1 of 11 |
| false-success | 7 of 11 | 9 of 15 |
| unproduced-variant | 6 of 10 | 3 of 6 |
| error-source-erasure | 3 of 8 | 6 of 8 |
| answers-twice | 4 of 8 | none found |
| unchecked-status | 6 of 7 | 6 of 7 |
| incomplete-copy | 2 of 6 | 2 of 2 |
| printed-pointer | 5 of 5 | 7 of 7 |
| swapped-arguments | 1 of 3 | 1 of 1 |
| unfed-metric | 2 of 2 | 4 of 4 |

### Sixth set

Chosen on 2026-12-26 in two parts. No owner of an earlier project is in it.

- The first part are the last 117 names of the list below. 112 were cloned and 95 could be read; the others have no module at their root, do not build on macOS or could not be downloaded. The build was that of commit cd175df.
- `assertless-test`, `inert-config-field`, `single-impl-interface` and `false-success` were changed because of what it showed, and their labels from there are in `labels.tsv`. The second part gave their numbers: 60 names from a new search with twelve other topics (networking, security, dns, proxy, tui, git, music, media, rss, web-server, api-gateway and game), of which 55 could be read, with the build of 54fa719.
- Labels of `answers-twice`, `printed-pointer`, `unchecked-status`, `error-source-erasure` and `incomplete-copy` from both parts count for 54fa719, because nothing about these rules changed in between. `dropped-error`, `untyped-json` and `unproduced-variant` were judged in the first part only.
- `unwired-code` was judged in the second part and failed there, with 17 of 25. After its causes were fixed, 40 of its findings in the first part were judged with the build of 70aad0d. Nobody had read them before.
- At most 4 findings of a rule from one project were judged.

### Fifth set

Chosen on 2026-12-26. Nobody picked these projects by hand. The search of GitHub gave 463 Go projects with 200 to 20,000 stars, a push after 2026-10-15, up to 50 MB and one of twelve topics: automation, backup, cli, database, devops, mcp, monitoring, mysql, postgresql, self-hosted, sqlite and storage. Owners in the manifest were left out, and names or descriptions that spoke of lists, books, tutorials or Kubernetes. One project of each owner was taken, in the order of the SHA-256 of the name.

- The first 150 of them were used to tune `silent-error`, `dropped-error`, `unset-field` and the other new rules. Those with a label are in `corpus`.
- The next 115 stayed closed until the rules were frozen. 25 of them have no module at their root, do not build on macOS or could not be downloaded. The other 90 were judged in two halves, because the network failed in the middle of the first run. The first half was read with the build of commit 81c8a3d, and the second with ae96988, after the causes of what was wrong in the first had been fixed.
- Labels of rules that find the same with both builds count for ae96988. For `duplicate-body`, `repeated-logic`, `unwired-code`, `mock-only-test`, `inert-config-field`, `error-source-erasure` and `incomplete-copy` only the second half is in `labels-heldout.tsv`, and their labels from the first are in `labels.tsv`.
- At most 4 findings of a rule from one project were judged.
- The kind is `application` if there is a command outside of examples and tools. Nobody has counted commits by agents.

What the first half gave for the rules that were changed after it:

| rule | commit | TP | judged | precision |
| --- | --- | ---: | ---: | ---: |
| duplicate-body | 81c8a3d | 18 | 25 | 0.72 |
| unwired-code | 81c8a3d | 18 | 25 | 0.72 |
| repeated-logic | 81c8a3d | 16 | 20 | 0.80 |
| mock-only-test | 81c8a3d | 7 | 11 | 0.64 |
| inert-config-field | 81c8a3d | 3 | 8 | 0.38 |
| error-source-erasure | 81c8a3d | 2 | 5 | 0.40 |
| incomplete-copy | 81c8a3d | 2 | 5 | 0.40 |

### Fourth set, used up

Chosen on 2026-12-25 with the same requirements, before gokage had run on any of it. None of the ten shares its main authors with a project in the manifest. Each passes a plain `go build ./... && go vet ./...`, which covers the module at the root; none has a `go.work`. Command lines with different flag libraries, servers with SQL and configuration files were wanted, and small dependency trees. The root modules have 28,000 to 159,000 lines of Go without tests, with comments and generated files (110,000 of the 141,000 lines of gqlgen are generated).

- Libraries: gqlgen (GraphQL server and generator) and atlas (database schemas). minisql, below, is a library too.
- Applications: golangci-lint (runner of linters), nats-server (messaging), listmonk (mailing lists), loop (daemon and command line for Lightning swaps).
- Written largely by agents: spirit (schema changes for MySQL), chroncal (terminal calendar), minisql (embedded SQL database) and acepanel (web panel for servers); 56, 99, 58 and 74 of the last 100 commits. chroncal names the agent in a line `Assisted-by`, the others as co-author. In the other six it is 0.
- Flags: urfave/cli in gqlgen, loop and acepanel; cobra and viper in golangci-lint and chroncal; pflag in golangci-lint and listmonk; kong in spirit; the standard library in nats-server.
- SQL: the servers listmonk (sqlx) and loop (database/sql with pgx and SQLite); also atlas, spirit and chroncal, and acepanel through gorm.
- Configuration files: nats-server has a syntax of its own, atlas a language in HCL; gqlgen and golangci-lint read YAML with a schema of their own.
- Tried and left out: maddy (its helper for PAM does not compile on macOS), sparrow (a clone of 381 MB), dtctl (145,000 lines, and golangci-lint and chroncal have cobra and viper already), pmg (builds, but close in its libraries to chroncal; acepanel adds a server). Left out without a clone: pocketbase (archived), centrifugo, memos, bruin and kopia (cloud SDKs), frp (Kubernetes client), nginx-ui (needs built web files), sqlc and pebble (45 and 48 of the last 100 commits name an agent, so they are in neither group).

What it gave, with the commit of the build:

| rule | commit | TP | judged | precision |
| --- | --- | ---: | ---: | ---: |
| unwired-code | 788c026 | 26 | 40 | 0.65 |
| repeated-logic | 788c026 | 23 | 30 | 0.77 |
| duplicate-body | 788c026 | 13 | 16 | 0.81 |
| silent-error | 788c026 | 6 | 9 | 0.67 |
| inert-config-field | 788c026 | 1 | 8 | 0.12 |
| assertless-test | 788c026 | 3 | 8 | 0.38 |
| any-with-one-type | 788c026 | 0 | 7 | 0.00 |
| invariant-argument | 788c026 | 5 | 5 | 1.00 |
| error-source-erasure | 788c026 | 2 | 3 | 0.67 |
| single-impl-interface | 788c026 | 0 | 3 | 0.00 |
| log-and-return | 788c026 | 1 | 2 | 0.50 |
| unproduced-variant | 788c026 | 1 | 2 | 0.50 |
| forwarding-wrapper | 788c026 | 1 | 1 | 1.00 |
| unwired-code, findings nobody had judged | b690d0b | 29 | 35 | 0.83 |
| repeated-logic, findings nobody had judged | b690d0b | 30 | 33 | 0.91 |
| write-only-field | b690d0b | 23 | 25 | 0.92 |
| unused-interface-method | b690d0b | 6 | 6 | 1.00 |
| mock-only-test | b690d0b | 1 | 5 | 0.20 |

The set is used up for these rules. For `unused-interface-method`, `mock-only-test` and `forwarding-wrapper` it had six findings or fewer, so `labels-heldout.tsv` keeps their larger round from before, and these labels are in `labels.tsv`. For `mock-only-test` that is the kinder choice; [benchmarks.md](../../docs/benchmarks.md) gives both numbers.

### Third set

Chosen on 2026-12-25 with the same requirements, before gokage had run on any of it. An `AGENTS.md` counts like a `CLAUDE.md` here. None of the ten shares its main authors with a project in the manifest. Each passes a plain `go build ./... && go vet ./...`; in the workspace that covers every module of `go.work`. Projects of medium size with contexts, databases, HTTP and many tests were preferred.

- Libraries: river (job queue on Postgres and SQLite, `go.work` with 10 modules) and watermill (event streams).
- Applications: rqlite (distributed database, SQLite through cgo in a dependency), distribution (container registry, vendored dependencies), certificates (certificate authority), cloudflared (tunnel client).
- Written largely by agents: cli-printing-press, agentic-orchestrator, oh-my-agentic-coder and nova-sprint; 58, 70, 82 and 77 of the last 100 commits. In the other six it is 0 to 5.
- Tried and left out: woodpecker (a plain build needs the generated web files), ailang (a command for WebAssembly does not build on macOS), agent-beacon (no module at its root and no `go.work`), GetStream/Agents (930 KLOC with tests), agnt (a clone of more than 500 MB with vendored dependencies), dex (builds, but close in kind to certificates).

What it gave, with the commit of the build:

| rule | commit | TP | judged | precision |
| --- | --- | ---: | ---: | ---: |
| write-only-field | 799f182 | 39 | 40 | 0.97 |
| duplicate-body | 799f182 | 30 | 37 | 0.81 |
| unwired-code | 799f182 | 30 | 40 | 0.75 |
| repeated-logic | 799f182 | 30 | 40 | 0.75 |
| stdlib-reimplementation | 9ae8c4a | 33 | 33 | 1.00 |
| forwarding-wrapper | 9ae8c4a | 9 | 11 | 0.82 |
| invariant-argument | 9ae8c4a | 3 | 5 | 0.60 |
| unproduced-variant | 9ae8c4a | 0 | 1 | 0.00 |
| single-impl-interface | e9d2e0d | 5 | 9 | 0.56 |
| inert-config-field | e9d2e0d | 5 | 9 | 0.56 |

unwired-code and repeated-logic were changed after that. At commit 9ae8c4a, 40 findings of each that nobody had judged were drawn from the second and third set, and 36 of each were right. The last two rows are all findings of both sets that nobody had judged. The sets are used up for these ten rules. The findings of four deleted rules were judged in both sets as well, at commit d82c4db: 14 of 48 were right.

### Second set, used up for the rules below

Each passes a plain `go build ./... && go vet ./...`; in the workspace that covers every module of `go.work`. Unlike in the first set, files with `import "C"` and a workspace were wanted.

- Libraries: go-redis and fyne (43 files with `import "C"`).
- Applications: k9s (terminal UI), adguardhome (DNS server, configuration in YAML), flyctl (command line over an API).
- Written largely by agents: crit, helm-ai-kernel (`go.work` with 6 modules) and trvl; 73, 60 and 82 of the last 100 commits. In the other five it is 0 to 12.
- Tried and left out: syncthing and navidrome (a plain build fails without generated files or tags), rclone and wazero (`go vet` complains), connect-go (small).

What it gave at commit 77da01e:

| rule | TP | judged | precision |
| --- | ---: | ---: | ---: |
| unwired-code | 34 | 39 | 0.87 |
| duplicate-body | 32 | 39 | 0.82 |
| single-impl-interface | 3 | 6 | 0.50 |

In 5 of the 32 copies the finding is right and its advice was not; counted as wrong, they leave 0.69. The advice has changed since, and what the rules find has not: the findings in the 20 repositories of `corpus` are the same as before. That build could not read fyne, so nothing from there is judged. At commit 052b141, with fyne:

| rule | TP | judged | precision |
| --- | ---: | ---: | ---: |
| unused-interface-method | 25 | 29 | 0.86 |
| write-only-field | 32 | 40 | 0.80 |
| forwarding-wrapper | 13 | 16 | 0.81 |
| invariant-argument | 11 | 22 | 0.50 |
| unproduced-variant | 3 | 7 | 0.43 |
| any-with-one-type | 0 | 2 | 0.00 |

At commit f5b86ad:

| rule | TP | judged | precision |
| --- | ---: | ---: | ---: |
| repeated-logic | 39 | 40 | 0.97 |
| stdlib-reimplementation | 30 | 32 | 0.94 |
| untyped-json | 4 | 11 | 0.36 |
| swapped-arguments | 0 | 5 | 0.00 |

At commit d82c4db:

| rule | TP | judged | precision |
| --- | ---: | ---: | ---: |
| mock-only-test | 33 | 36 | 0.92 |
| assertless-test | 28 | 35 | 0.80 |

For rules that are not in these tables the set is still held out: nobody has looked at their findings there.

### First set, used up

quic-go, go-git, headscale, miniflux, restic, cc-fleet, sidecar and entire moved to `corpus` when their findings led to changes in the rules. This is what they gave at commit 3d07faa:

| rule | TP | judged | precision |
| --- | ---: | ---: | ---: |
| unwired-code | 28 | 36 | 0.78 |
| duplicate-body | 23 | 30 | 0.77 |
| single-impl-interface | 4 | 6 | 0.67 |
| context-dropped | 3 | 17 | 0.18 |

That build crashed on restic with a stack overflow, so the findings there come from a patched build.
