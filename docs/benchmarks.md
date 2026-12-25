# Benchmarks

All numbers come from real repositories at the commits in [manifest.tsv](../scripts/corpus/manifest.tsv). [scripts/corpus](../scripts/corpus/README.md) has the scripts, the labels and the rules for labelling.

## Precision

A finding is right when a maintainer would accept a change that addresses it. It is wrong when gokage misread the code, and also when it read the code correctly and a change is not worth the trouble there.

The rules are tested on held-out projects. A frozen build runs on repositories that had no part in the development, and a sample of its findings is judged. Once the rules are changed because of what it showed, those projects are used up and new ones take their place.

The first set was quic-go, go-git, headscale, miniflux, restic, cc-fleet, sidecar and entire. The second was go-redis, k9s, AdGuard Home, flyctl, crit, trvl, helm-ai-kernel and fyne. The third was river, watermill, rqlite, distribution, step-ca (`certificates`), cloudflared, cli-printing-press, agentic-orchestrator, oh-my-agentic-coder and nova-sprint. The fourth was gqlgen, atlas, golangci-lint, nats-server, listmonk, loop, spirit, chroncal, minisql and acepanel.

| Rule | First set | Second set | Third set | Fourth set | Last round | 95% interval of the last |
|---|---:|---:|---:|---:|---:|---:|
| `stdlib-reimplementation` | | 30 of 32 | **33 of 33** | not judged | 1.00 | 0.90 to 1.00 |
| `write-only-field` | | 32 of 40 | 39 of 40 | **23 of 25** | 0.92 | 0.75 to 0.98 |
| `mock-only-test` | | **33 of 36** | | 1 of 5 | 0.92 | 0.78 to 0.97 |
| `repeated-logic` | | 39 of 40 | 30 of 40, then 36 of 40 | 23 of 30, then **30 of 33** | 0.91 | 0.76 to 0.97 |
| `unused-interface-method` | | **25 of 29** | | 6 of 6 | 0.86 | 0.69 to 0.95 |
| `invariant-argument` | | 11 of 22 | **3 of 5** | **5 of 5** | 0.83 | 0.55 to 0.95 |
| `unwired-code` | 28 of 36 | 34 of 39 | 30 of 40, then 36 of 40 | 26 of 40, then **29 of 35** | 0.83 | 0.67 to 0.92 |
| `forwarding-wrapper` | | 13 of 16 | **9 of 11** | 1 of 1 | 0.82 | 0.52 to 0.95 |
| `duplicate-body` | 23 of 30 | 32 of 39 | 30 of 37 | **13 of 16** | 0.81 | 0.57 to 0.93 |
| `error-source-erasure` | | | 1 of 3 | **2 of 3** | 0.67 | 0.21 to 0.94 |
| `silent-error` | | | 13 of 28 | **6 of 9** | 0.67 | 0.35 to 0.88 |
| `stringly-matched-error` | | | **7 of 12** | none found | 0.58 | 0.32 to 0.81 |
| `log-and-return` | | | 8 of 11 | **1 of 2** | 0.50 | 0.09 to 0.91 |
| `unproduced-variant` | | 3 of 7 | 0 of 1 | **1 of 2** | 0.50 | 0.09 to 0.91 |
| `assertless-test` | | 28 of 35 | | **3 of 8** | 0.38 | 0.14 to 0.69 |
| `untyped-json` | | **4 of 11** | none found | none found | 0.36 | 0.15 to 0.65 |
| `inert-config-field` | | | 5 of 9 | **1 of 8** | 0.12 | 0.02 to 0.47 |
| `single-impl-interface` | 4 of 6 | 3 of 6 | 5 of 9 | **0 of 3** | 0.00 | 0.00 to 0.56 |
| `swapped-arguments` | | **0 of 5** | none found | none found | 0.00 | 0.00 to 0.43 |

To run by default, a rule needs 0.80 in its last round and also 0.80 on all current [labels](../scripts/corpus) together, with 30 judged findings in all. [precision.md](../scripts/corpus/results/precision.md) has the numbers for all labels. Some details:

- The judges were coding agents that had not worked on the rules, and were told to look for a reason why each finding is wrong. No maintainer of these projects was asked.
- Up to 40 findings of each rule were judged. They were picked in the order of their hashes, which is random but can be repeated, with a limit for each repository.
- Each rule was changed between its rounds, and two failed on the fourth set at first. `unwired-code` had made a guess about which modules nobody imports, and was wrong for spirit and nats-server. It makes no guess any more. `repeated-logic` no longer reports small functions.
- For the second round of these two on the fourth set no unseen projects were left. It used findings from the same ten projects that nobody had judged. The causes that were fixed had been seen there, so the numbers are kinder than those of a new set would be. The judge called 6 of the 29 right findings of `unwired-code` borderline.
- `mock-only-test` was wrong in 4 of 5 findings on the fourth set. Three of these tests use `sql.Open` with a driver that the project registers, which is fixed now. The fourth reads a variable of a library that `init` has set, and is still reported. No unseen project has been judged since. Five findings are too few for a round; with the round before they make 34 of 41, or 0.83.
- `assertless-test` had passed with 0.80 exactly. With the fourth set it is at 31 of 43, or 0.72, so it is experimental now.
- `invariant-argument` was the same on the third and the fourth set and on two findings in k9s, so these count as one round, 10 of 12.
- `duplicate-body` passed by less than one finding, twice.
- The numbers of the rules about errors in the column of the third set are from the second and third set together. The last round of `single-impl-interface` and `inert-config-field` on the third set took all findings from both that nobody had judged.
- `forwarding-wrapper` got its number before exported functions were left out of it. Of the labels about unexported functions 28 of 29 are right, of those about exported ones 2 of 10.
- 18 of the 33 findings of `stdlib-reimplementation` are of one kind: a loop that collects the keys of a map, and a sort.
- The two rules about tests got most of their right findings in trvl and helm-ai-kernel. Without these two projects, `mock-only-test` was at 9 of 12 in its second set.
- Seven rules were deleted after their round: `any-with-one-type` (0 of 2, then 0 of 7), `context-dropped` (3 of 17, then 10 of 36), `query-in-loop` (5 of 18), `resource-recreated-per-call` (8 of 23), `unclosed-owner` (1 of 6), `lock-held-across-blocking` (1 of 5) and `must-on-input` (0 of 1). Their labels are no longer kept.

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

Measured on 2026-12-25 on an Apple M5 Pro with 18 cores and 48 GB, macOS, Go 1.27.5, with the nine rules that run by default. Three runs of each, one at a time. The machine was busy with other work, so an idle one should do better.

| Project | KLOC | Empty cache | Cached | Memory, empty cache | Memory, cached |
|---|---:|---|---|---:|---:|
| miniflux | 40 | 0.5 to 0.6 s | 0.05 s | 0.4 GB | 0.05 GB |
| etcd | 109 | 0.7 s | 0.1 s | 0.6 GB | 0.1 GB |
| gh | 128 | 0.9 to 1.1 s | 0.1 s | 0.5 GB | 0.1 GB |
| Prometheus | 170 | 1.7 to 1.9 s | 0.1 to 0.2 s | 1.5 GB | 0.2 GB |
| Kubernetes | 2184 | 6.4 to 7.3 s | 0.9 to 1.0 s | 3.2 GB | 1.3 GB |

"Empty cache" is the cache of gokage. The dependencies were downloaded, and the caches of the `go` command were filled. Memory is the largest resident size of the gokage process; the `go` command it starts is not in it.

`gokage fix` takes longer, because it builds and vets the project: 11 to 86 seconds on the seven held-out projects, with a peak of up to 3 GB for the largest process.
