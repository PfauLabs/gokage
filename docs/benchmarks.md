# Benchmarks

All numbers come from real repositories at the commits in [manifest.tsv](../scripts/corpus/manifest.tsv). [scripts/corpus](../scripts/corpus/README.md) has the scripts, the labels and the rules for labelling.

## Precision

A finding is right when a maintainer would accept a change that addresses it. It is wrong when gokage misread the code, and also when it read the code correctly and a change is not worth the trouble there.

The rules are tested on held-out projects. A frozen build runs on repositories that had no part in the development, and a sample of its findings is judged. Once the rules are changed because of what it showed, those projects are used up and new ones take their place.

The first set was quic-go, go-git, headscale, miniflux, restic, cc-fleet, sidecar and entire. The second was go-redis, k9s, AdGuard Home, flyctl, crit, trvl, helm-ai-kernel and fyne. The third was river, watermill, rqlite, distribution, step-ca (`certificates`), cloudflared, cli-printing-press, agentic-orchestrator, oh-my-agentic-coder and nova-sprint. The fourth was gqlgen, atlas, golangci-lint, nats-server, listmonk, loop, spirit, chroncal, minisql and acepanel. The fifth is 90 projects that a hash picked from the search results of GitHub; [scripts/corpus](../scripts/corpus/README.md#fifth-set) says how. The sixth is [150 more](../scripts/corpus/README.md#sixth-set), chosen in the same way, the seventh [790 more](../scripts/corpus/README.md#seventh-set) in three groups, the eighth [787 more](../scripts/corpus/README.md#eighth-set) in two, the ninth [943 more](../scripts/corpus/README.md#ninth-set), and the tenth [1,872 more](../scripts/corpus/README.md#tenth-set) in two.

| Rule | First set | Second set | Third set | Fourth set | Fifth set | Sixth set | Seventh set | Eighth set | Ninth set | Tenth set | Last round | 95% interval of the last |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `unchecked-status` | | | | | 2 of 2 | 6 of 10 | 6 of 7, then 6 of 7, then 2 of 2 | 9 of 12, then **16 of 16** | | | 1.00 | 0.81 to 1.00 |
| `answers-twice` | | | | | 1 of 1 | 11 of 11 | 4 of 8, then **12 of 12** | | | | 1.00 | 0.76 to 1.00 |
| `forwarding-wrapper` | | 13 of 16 | 9 of 11 | 1 of 1 | **12 of 12** | | | | | | 1.00 | 0.76 to 1.00 |
| `printed-pointer` | | | | | 5 of 7 | 14 of 14 | 5 of 5, then 7 of 7, then **12 of 12** | | | | 1.00 | 0.76 to 1.00 |
| `stdlib-reimplementation` | | 30 of 32 | 33 of 33 | not judged | **12 of 12** | | | | | | 1.00 | 0.76 to 1.00 |
| `dead-channel` | | | | | | | **10 of 10** | | | | 1.00 | 0.72 to 1.00 |
| `repeated-logic` | | 39 of 40 | 30 of 40, then 36 of 40 | 23 of 30, then 30 of 33 | 16 of 20, then **24 of 25** | | | | | | 0.96 | 0.80 to 0.99 |
| `unset-field` | | | | | **47 of 49** | | | | | | 0.96 | 0.86 to 0.99 |
| `duplicate-body` | 23 of 30 | 32 of 39 | 30 of 37 | 13 of 16 | 18 of 25, then **38 of 40** | | | | | | 0.95 | 0.83 to 0.99 |
| `write-only-field` | | 32 of 40 | 39 of 40 | 23 of 25 | **19 of 20** | | | | | | 0.95 | 0.76 to 0.99 |
| `mock-only-test` | | 33 of 36 | | 1 of 5 | 7 of 11, then **16 of 17** | | | | | | 0.94 | 0.73 to 0.99 |
| `silent-error` | | | 13 of 28 | 6 of 9 | **60 of 64** | | | | | | 0.94 | 0.85 to 0.98 |
| `invariant-argument` | | 11 of 22 | 3 of 5 | 5 of 5 | **13 of 14** | | | | | | 0.93 | 0.69 to 0.99 |
| `unwired-code` | 28 of 36 | 34 of 39 | 30 of 40, then 36 of 40 | 26 of 40, then 29 of 35 | 18 of 25, then 35 of 40 | 17 of 25, then **37 of 40** | | | | | 0.93 | 0.80 to 0.97 |
| `log-and-return` | | | 8 of 11 | 1 of 2 | **24 of 26** | | | | | | 0.92 | 0.76 to 0.98 |
| `unused-interface-method` | | 25 of 29 | | 6 of 6 | **11 of 12** | | | | | | 0.92 | 0.65 to 0.99 |
| `assertless-test` | | 28 of 35 | | 3 of 8 | 27 of 34 | 29 of 41, then 16 of 22 | 25 of 45, then **36 of 40** | | | | 0.90 | 0.77 to 0.96 |
| `unproduced-variant` | | 3 of 7 | 0 of 1 | 1 of 2 | 0 of 3 | 5 of 9 | 6 of 10, then 3 of 6, then 15 of 18 | **18 of 20**, then 8 of 8 | | | 0.90 | 0.70 to 0.97 |
| `inert-config-field` | | | 5 of 9 | 1 of 8 | 3 of 8, then 11 of 17 | 13 of 20, then 16 of 21 | 26 of 44, then **26 of 29** | | | | 0.90 | 0.74 to 0.96 |
| `unfed-metric` | | | | | 1 of 1 | | 2 of 2, then 4 of 4, then 6 of 6 | **26 of 30**, then none found | | | 0.87 | 0.70 to 0.95 |
| `untyped-json` | | 4 of 11 | none found | none found | 0 of 2 | 7 of 11 | 14 of 20, then 11 of 11, then 15 of 18 | 24 of 30, then **25 of 30** | | | 0.83 | 0.66 to 0.93 |
| `stringly-matched-error` | | | 7 of 12 | none found | **15 of 18** | | | | | | 0.83 | 0.61 to 0.94 |
| `false-success` | | | | | | 3 of 4, then 2 of 3 | 7 of 11, then 9 of 15, then 4 of 8 | | **25 of 30** | | 0.83 | 0.66 to 0.93 |
| `single-impl-interface` | 4 of 6 | 3 of 6 | 5 of 9 | 0 of 3 | 5 of 12 | 17 of 22, then 17 of 21 | 25 of 34, then 19 of 24, then **33 of 45** | | | | 0.73 | 0.59 to 0.84 |
| `error-source-erasure` | | | 1 of 3 | 2 of 3 | 2 of 5, then 1 of 2 | 7 of 12 | 3 of 8, then 6 of 8, then **9 of 13** | | | | 0.69 | 0.42 to 0.87 |
| `never-registered` | | | | | | | 3 of 3 | **8 of 12**, then 1 of 1 | | | 0.67 | 0.39 to 0.86 |
| `phantom-setting` | | | | | | | 2 of 12, then 1 of 11, then 10 of 12 | 5 of 14, then 5 of 6 | **28 of 42** | | 0.67 | 0.52 to 0.79 |
| `one-sided-context-key` | | | | | | | 8 of 10 | 6 of 6, then 2 of 2 | **6 of 13** | | 0.46 | 0.23 to 0.71 |
| `swapped-arguments` | | 0 of 5 | none found | none found | 1, not judged | 1 of 1 | 1 of 3, then 1 of 1, then 2 of 4 | | 6 of 26 | 7 of 11, then **3 of 9** | 0.33 | 0.12 to 0.65 |

To run by default, a rule needs 0.80 in its last round and also 0.80 on all current [labels](../scripts/corpus) together, with 30 judged findings in all. [precision.md](../scripts/corpus/results/precision.md) has the numbers for all labels. Some details:

- The judges were coding agents that had not worked on the rules, and were told to look for a reason why each finding is wrong. No maintainer of these projects was asked.
- The fifth set was judged in two halves. In the first one, 52 projects, `duplicate-body`, `unwired-code` and `mock-only-test` failed. Their causes were fixed: code under `examples`, helpers of a template that other projects start from, tests that run the program through testscript, and short copies in packages that have nothing to do with each other. The second half, 38 projects that nobody had looked at, gives the numbers in bold. Rules that found the same with both builds have the sum of the two halves.
- Two judges read the findings of `silent-error` and `unset-field` in the first half without knowing of each other, and agreed on all 58.
- The sixth set is 95 projects from the end of the list that gave the fifth, and then 55 from another search, with topics such as networking, security, git and games. The rules in the column with two numbers were changed in between. The second number of `unwired-code` comes from the first 95, where nobody had looked at its findings.
- The seventh set has three groups, and most rules were changed after each of them. `assertless-test` and `inert-config-field` failed on the first group and passed on the second. Nothing has been changed because of what they got wrong there apart from two small causes, so the third group was not judged for them. `dead-channel` found the same with the builds for the second and the third group, so it has the sum of both.
- The eighth set has two groups, and only the seven rules in its column were judged on it. It was settled before the second group ran that it counts for a rule with at least ten findings there, and the first one for all others. So `untyped-json` and `unchecked-status` have the number of the second group, and `unproduced-variant` keeps its 18 of 20 although the second group gave 8 of 8. The labels of the smaller groups are with the others.
- On the first group of the eighth set `phantom-setting` got 5 of 14. Four of the wrong ones are in a project that turns its arguments to lower case before it reads them, and four are variables that every job on GitHub has. The second group gave 5 of 6.
- The ninth set was one group and one frozen build. It counts for the five rules in its column.
- `false-success` was wrong twice in lessons whose next line panics when the write has failed, once where the database deletes the rows by itself, once about a log file and once about a function that never fails.
- `swapped-arguments` had learned to look at the fields of structs shortly before. All 14 findings of that kind were wrong, because code builds the other end of a transfer or a reply on purpose. That part is gone again. Of the other 12 findings 6 were right.
- The tenth set was for `swapped-arguments` alone. The first group gave 7 of 11. All four wrong ones were exchanged on purpose: a function that calls itself, one that calls its inverse, the server side of a connection, and a helper with an order of its own. The rule knows these cases now.
- The second group still gave only 3 of 9. In five of the wrong ones the caller uses the name of a parameter for something else, such as `link` for the text that a link holds. The code does not say so, and the rule stays experimental. Two judges agreed on all 20 findings of the set.
- `one-sided-context-key` was wrong about values that only tests put into a context, or that a part of the program outside of the repository reads.
- `never-registered` was wrong four times in one project, which registers its metrics by reflection. That is fixed, and the rule needs more findings.
- `phantom-setting` was right in 3 of 23 findings on the first two groups. It did not know of flags that are put together from parts, that come from a specification in JSON or that belong to a program in another language. On the third group it was right in 10 of 12.
- `single-impl-interface` had 0.81 on the sixth set and has 0.73 on the largest sample so far. Most of its wrong findings are a matter of taste and nothing that a fixed rule could see.
- Up to 40 findings of each rule were judged in a round. They were picked in the order of their hashes, which is random but can be repeated, with a limit for each repository.
- Each rule was changed between its rounds, and two failed on the fourth set at first. `unwired-code` had made a guess about which modules nobody imports, and was wrong for spirit and nats-server. It makes no guess any more. `repeated-logic` no longer reports small functions.
- For the second round of these two on the fourth set no unseen projects were left. It used findings from the same ten projects that nobody had judged. The causes that were fixed had been seen there, so the numbers are kinder than those of a new set would be. The judge called 6 of the 29 right findings of `unwired-code` borderline.
- `mock-only-test` was wrong in 4 of 5 findings on the fourth set. Three of these tests use `sql.Open` with a driver that the project registers, which is fixed now. The fourth reads a variable of a library that `init` has set, and is still reported.
- The numbers of the rules about errors in the column of the third set are from the second and third set together. The last round of `single-impl-interface` and `inert-config-field` on the third set took all findings from both that nobody had judged.
- `forwarding-wrapper` got its number before exported functions were left out of it. Of the labels about unexported functions 28 of 29 are right, of those about exported ones 2 of 10.
- 18 of the 33 findings of `stdlib-reimplementation` are of one kind: a loop that collects the keys of a map, and a sort.
- The two rules about tests got most of their right findings in trvl and helm-ai-kernel. Without these two projects, `mock-only-test` was at 9 of 12 in its second set.
- Nine rules were deleted after their round: `dropped-error` (11 of 20, and 54 of 125 with all labels), `incomplete-copy` (4 of 10, then 5 of 15), `any-with-one-type` (0 of 2, then 0 of 7), `context-dropped` (3 of 17, then 10 of 36), `query-in-loop` (5 of 18), `resource-recreated-per-call` (8 of 23), `unclosed-owner` (1 of 6), `lock-held-across-blocking` (1 of 5) and `must-on-input` (0 of 1). Their labels are no longer kept.

## What gokage misses

Two judges ordered the packages of some held-out projects by a hash, took the first ones that were large enough, and looked for dead and copied code by hand.

| Projects | Packages | Dead code found | Copies found | Together |
|---|---:|---:|---:|---:|
| step-ca, rqlite, agentic-orchestrator | 18 | 12 of 17 | 4 of 6 | 16 of 23 |
| loop, spirit, chroncal | 8 | 8 of 11 | 1 of 5 | 9 of 16 |

The missing ones are code that only the tests of other packages use, constants of a group, and copies with small differences, such as other texts in their errors.

Both counts are from before gokage began to leave alone what other modules can import. On the 20 projects below, `unwired-code` went from 1882 findings to 1449 by that. Of 60 judged findings about such names 45 were right, so gokage misses real dead code there on purpose. `public = "none"` brings them back, see [Public API](configuration.md#public-api).

## Findings by project

Two of the rules that run by default, on 5.2 million lines of production Go. KLOC is thousands of lines that are not blank, without tests. "Agent-written" means that the repository has a `CLAUDE.md` or `AGENTS.md` and most of its recent commits name an agent, or its authors say so.

| Repository | Kind | KLOC | `unwired-code` | `duplicate-body` | Findings per KLOC |
|---|---|---:|---:|---:|---:|
| [spf13/cobra](https://github.com/spf13/cobra) | library | 6 | 0 | 0 | 0.00 |
| [pelletier/go-toml](https://github.com/pelletier/go-toml) | library | 10 | 2 | 0 | 0.20 |
| [quic-go/quic-go](https://github.com/quic-go/quic-go) | library | 38 | 6 | 0 | 0.16 |
| [golang/tools](https://github.com/golang/tools) | library | 261 | 59 | 1 | 0.23 |
| [go-git/go-git](https://github.com/go-git/go-git) | library | 65 | 13 | 2 | 0.23 |
| [caddyserver/caddy](https://github.com/caddyserver/caddy) | application | 70 | 2 | 4 | 0.09 |
| [tailscale/tailscale](https://github.com/tailscale/tailscale) | application | 354 | 35 | 5 | 0.11 |
| [restic/restic](https://github.com/restic/restic) | application | 44 | 6 | 0 | 0.14 |
| [kubernetes/kubernetes](https://github.com/kubernetes/kubernetes) | application | 2184 | 106 | 84 | 0.09 |
| [cli/cli](https://github.com/cli/cli) | application | 128 | 11 | 5 | 0.12 |
| [etcd-io/etcd](https://github.com/etcd-io/etcd) | application | 109 | 8 | 2 | 0.09 |
| [prometheus/prometheus](https://github.com/prometheus/prometheus) | application | 170 | 18 | 2 | 0.12 |
| [miniflux/v2](https://github.com/miniflux/v2) | application | 40 | 10 | 0 | 0.25 |
| [juanfont/headscale](https://github.com/juanfont/headscale) | application | 127 | 11 | 3 | 0.11 |
| [gohugoio/hugo](https://github.com/gohugoio/hugo) | application | 141 | 24 | 0 | 0.17 |
| [entireio/cli](https://github.com/entireio/cli) | agent-written | 426 | 12 | 11 | 0.05 |
| [ethanhq/cc-fleet](https://github.com/ethanhq/cc-fleet) | agent-written | 43 | 17 | 3 | 0.47 |
| [gastownhall/beads](https://github.com/gastownhall/beads) | agent-written | 464 | 348 | 32 | 0.82 |
| [charmbracelet/crush](https://github.com/charmbracelet/crush) | agent-written | 157 | 199 | 7 | 1.31 |
| [marcus/sidecar](https://github.com/marcus/sidecar) | agent-written | 362 | 562 | 69 | 1.74 |

Exported names that other modules can import are left alone, so there is less to find where much of the code is outside of `internal/`. Some of these findings are wrong, so do not read the table as a ranking of projects. Agent-written projects have both the highest counts and one of the lowest.

## Speed and memory

Measured on 2026-12-26 on an Apple M5 Pro with 18 cores and 48 GB, macOS, Go 1.27.5, with the 13 rules that run by default. Medians of three runs, one at a time.

| Project | KLOC | Empty cache | Cached | Memory, empty cache | Memory, cached |
|---|---:|---|---|---:|---:|
| miniflux | 40 | 0.5 s | 0.05 s | 0.4 GB | 0.05 GB |
| etcd | 109 | 0.6 s | 0.1 s | 0.6 GB | 0.1 GB |
| gh | 128 | 0.8 s | 0.1 s | 0.4 GB | 0.1 GB |
| Prometheus | 170 | 1.6 s | 0.1 s | 1.2 GB | 0.2 GB |
| Kubernetes | 2184 | 6.1 s | 1.0 s | 2.7 GB | 1.3 GB |

"Empty cache" is the cache of gokage. The dependencies were downloaded, and the caches of the `go` command were filled. Memory is the largest resident size of the gokage process; the `go` command it starts is not in it.

`gokage fix` takes longer, because it builds and vets the project: 11 to 86 seconds on the seven held-out projects, with a peak of up to 3 GB for the largest process.
