# Rule plan

Status: stage 1, 2026-12-25. This page decides which rules get built, in which order, and what each needs from the extraction. It started from a draft of 54 rules.

A rule is taken only if it needs the whole program or is clearly more precise than what exists. "Existing" sums up runs of golangci-lint, staticcheck, deadcode, unparam, dupl, nilaway, deslop and go-lint on crush, cli and beads.

## How a rule ships

1. It starts in `experimental`, which runs only on request.
2. It moves to `slop` (errors) or `architecture` (warnings) at a precision of 0.80 on 30 or more labelled findings, with some from repositories it was not tuned on.
3. The labels live in `scripts/corpus`. A test fails when a rule outside `experimental` has no passing row.

## Facts

| Short name | Fact |
|---|---|
| decl | Declarations with position, extent, signature, export status |
| ref | Resolved references: from, to, access (read, write, call, address, type) |
| conv | Concrete type converted to an interface, and which types are reachable from it |
| mset | Method sets and interface methods by name and signature |
| ifaces | Interface methods found anywhere in the source of dependencies |
| tag | Struct tags; which types reach a decoder or an encoder |
| body | Normalized body: hash, size, and the statements with their names and literals |
| err | Fate of every error result: returned, wrapped, logged, compared, dropped |
| args | Origin of every argument: constant, parameter, name, static type |
| flow | Functions and concrete types that flow into parameters, fields, variables, results |
| cfg | Order inside a function: loops, guards, what a branch returns (SSA) |
| model | Library models: harmless error, logs, decodes |

## Wave 1: skeleton

| Rule | Proof | False positives come from | Existing | Facts |
|---|---|---|---|---|
| `unwired-code` | No path from `main`, `init`, or public API; only tests reach it, or nothing does | Reflection, templates, build tags, linkname, public API of libraries, test support packages | `deadcode` keeps methods of anything that meets an interface; `staticcheck` gives up on exported names | decl ref conv mset ifaces |
| `duplicate-body` | Same signature and same resolved body | Twins behind build tags, versioned packages, methods an interface asks for | `dupl` found 44 of 229 groups | decl body |
| `silent-error` | A loop without `rows.Err()`, a write or an archive whose error nobody looks at, a deferred call that gets `err` too early, `return tx.Rollback()` in place of the error | Errors that mean nothing (`Close` after reading, `strings.Builder`), documented fallbacks | `errcheck` with blanks: 731 findings on crush; `nilerr`: 2 of 18 real | err model |
| `inert-config-field` | The type is decoded, the field is never read | Encoded again, compared, printed, read by reflection or a template | None | decl ref tag conv |
| `phantom-setting` | A variable in `.env.example` whose name stands in no code | Other programs, names that are put together or spelled in another way | None | text |
| `phantom-command` | A package or a make target in the README that does not exist | Other repositories, placeholders, texts about other versions | None | text |
| `phantom-example` | A Go example in the documentation that uses a name or a package of the project which does not exist | Variables with the name of a package, code that the reader writes, the past | None | text, declarations |
| `phantom-reference` | A name in a comment that no code has: a link, a name with its package or type, or the first word above a declaration | The past, other programs, code in comments | `revive` and `staticcheck` look at the first word above exported names | text |

## Wave 2: errors

SSA per package and the flow facts come first. `context-dropped` and `lock-held-across-blocking` belonged here as well and are in the table at the end.

| Rule | Proof | False positives come from | Existing | Facts |
|---|---|---|---|---|
| `false-success` | The error of a write is dropped, and one of the next three statements prints, logs or returns a text that says it has worked | Texts about something else, notes about the work | None | cfg args ref |
| `unchecked-status` | The body of an HTTP answer goes to a file, or is decoded and returned, and no function on the way reads the status | Clients that turn a bad status into an error, answers with a field for it | `bodyclose` looks at `Close` only | call ref |
| `answers-twice` | A branch ends with an error answer, and code after it answers again | Helpers that write under a condition | None | call ref |
| `never-matching-error` | A question for an error that nothing returns, or that `==` cannot see because it is always wrapped | A second question that looks deeper, public variables | `errorlint` flags every `==` | err ref |
| `stringly-matched-error` | Text of an error from our own code is searched | Errors of other programs | None | err ref |
| `log-and-return` | The same error is logged at two levels of one call chain | Different audiences (metrics, audit) | `deslop`, mostly wrong | err ref |

## Wave 3: needless abstractions and dead contracts

| Rule | Proof | False positives come from | Existing | Facts |
|---|---|---|---|---|
| `unused-interface-method` | Nobody calls the method through the interface | Sealed interfaces, method sets a library asks for | `iface`: 12% right | ref mset conv |
| `invariant-argument` | Every call passes nothing, an empty value or the same `bool`; other literals were right in one of three cases | Functions used as values, build tag twins | `unparam` inside a package | args flow |
| `forwarding-wrapper` | The body only passes its parameters on, and the name says nothing new | Interface duties, export of an internal function | None | body ref |
| `write-only-field` | A field that is set and never read, exported ones included | Reflection, `==`, map keys, printing | `unused`, unexported only | ref conv tag |
| `unset-field` | A field that is read and never set, tests included | Reflection, decoders, containers | None | ref conv tag |
| `unfed-metric` | A Prometheus metric that is registered and never updated | Metrics handed on | None | ref |
| `one-sided-context-key` | A key that is only read from a context, or only put into one | Keys handed on, plain strings | None | ref |
| `never-registered` | A Prometheus metric that is updated and not registered, a cobra command that is set up and not added | Values handed on | None | ref |
| `dead-channel` | A channel in a field or variable that the code only receives from, or only sends on | Channels handed on | None | ref |
| `unproduced-variant` | A constant that is checked for but never produced | Zero value, conversion from integers, decoding | None | ref args |

## Wave 4: copies and data

| Rule | Proof | False positives come from | Existing | Facts |
|---|---|---|---|---|
| `repeated-logic` | Bodies equal but for a few places, code that repeats a function, shared blocks | Tables, command boilerplate, copies that must stay apart | `dupl` ignores names, so tables win | body (tree) |
| `stdlib-reimplementation` | A whole helper equals a function of `slices`, `maps` or `cmp` | Older Go version | modernizers, in part | body |
| `forgotten-rename` | A condition, flag or tag that uses the value of its neighbour, while the one with its own name is unused | Second names, one value for two places on purpose | `go vet` for json and xml tags | ast types |
| `printed-pointer` | A `*string`, `*int` or `*bool` among the arguments of `fmt` or of a function that hands them on | Addresses that are meant | `go vet` for `%s` only | args ref |
| `untyped-json` | `map[string]any` walked by three or more literal keys | Truly open data | None | cfg |

## Wave 5: tests

| Rule | Proof | False positives come from | Existing | Facts |
|---|---|---|---|---|
| `assertless-test` | A test that can only fail by panic, helpers included | Compile-time and race tests, tests that say they only look for a panic | `deslop`: 1 of 2 | ref args |
| `mock-only-test` | A test that reaches no production code | Tests of the test kit | None | ref |

## Wave 6: structure (`architecture`)

Five rules were planned: `tangle`, `init-side-effect`, `field-leak`, `wide-directory` and `dependency-for-one-item`. A prototype of each ran on the corpus, and none was both precise and common enough to keep. The table below has the numbers.

## Dropped or merged

| Draft rule | Why |
|---|---|
| `detached-fallible-goroutine` | `errcheck` reports `go f()` |
| `global-mutable-state` | `reassign` |
| `long-file` | `revive` |
| `time-in-test` | A lint ban on `time.Sleep` does it; precision was 0.63 in `kotachi` |
| `panic-reachable-from-exported` | Bounds cannot be proved here; assertions and nil belong to `nilaway` and `forcetypeassert`. `must-on-input` was tried for the rest, see below |
| `test-only-api` | Same finding as `unwired-code` |
| `unsupplied-option` | A `WithX` nobody calls is `unwired-code` |
| `bool-literal-argument` | Part of `invariant-argument` |
| `unused-result` | `unparam` |
| `shim-reexport` | Rare in Go: aliases are mostly migration on purpose |
| `lock-order-cycle` | Two instances of one type look the same |
| `needless-copy` | Needs to know who keeps or changes both values |
| `goroutine-without-stop` | Built and removed: all it found in 20 repositories were goroutines that should live as long as the process |
| `typed-nil-error` | Built and removed: no real finding in 20 repositories, and false ones under conditions that ask for nil through a function |
| `type-clone` | Two structs with the same fields and a conversion by hand. Tried on 20 repositories: of 37 pairs outside of kubernetes, 5 were worth a change. The others were the wire, database or domain side of a layer, half of them without a tag or a name that says so |
| `fake-implementation` | Judges intent; needs its own study of agent-written stubs first |
| `overwide-interface` | Nearly every function that takes a wide interface needs one or two of its methods: 339 findings on nine projects, and none of 28 looked at asked for a change |
| `pub-without-workspace-user` | 1,326 findings on nine projects. Constructors, commands and methods of unexported types are exported by habit; 6 of 17 were worth a change |
| `single-instantiation-generic` | 25 findings, 5 right. Most were containers and iterators in general packages, or helpers that need another type on another system |
| `pass-through-layer` | 10 findings, none right: decorators, adapters for an interface, retrying clients |
| `synonym-function` | With equal names it is `duplicate-body` or `forwarding-wrapper`; with others, the names say what each is for (`State` and `Nonce` both call `randomToken`) |
| `accessor-beside-exported-field` | 4 findings, 1 right. Go does not allow a field and a method of one name, so getters come with unexported fields |
| `query-in-loop` | Built and removed: 34 findings on 20 projects, 33 of them in one, and 5 of 18 right on held-out ones. The code does not say how many elements there are: most loops ran over a handful. With a function for many elements in the project it looked stronger, but that gave 8 findings in one project, 4 of them right |
| `resource-recreated-per-call` | Built and removed: 23 findings on 20 projects, 8 of 23 right on held-out ones. That a loop calls a function does not mean it runs often, and most patterns stood beside a request, a process or a file that costs far more. Of all transports that a function makes and drops on those 20, one is made for each request |
| `unclosed-owner` | Built and removed: 9 findings on 20 projects, 5 right by a strict reading, and 1 of 6 on held-out ones. The process often ends with the function. About 750 lines of analysis for that |
| `must-on-input` | Built and removed: 8 findings on 20 projects, 4 right by a strict reading, and the only one on held-out projects was wrong. Rare, and half of it in tools that end with `log.Fatal` anyway |
| `tangle` | Directories that import each other through different packages: 32 groups in 17 of 19 repositories, so it is how Go projects look. Of 16 pairs that one or two imports tie together, 5 were worth a change. The others were packages of types or names made to be imported from everywhere, commands that share a helper, and a server below `http/` that wires the handlers |
| `init-side-effect` | About 20 places in 20 repositories, apart from reading the environment, and 5 worth a change: a goroutine, a directory that is created, two searches of `PATH` and a panic without a working directory. The others look up the home directory, connect two packages of one project, serve a debug log on request, or do what the package says it is for |
| `field-leak` | Maps and slices that a method returns while others change their elements under a lock: 10 methods in 19 repositories, 1 worth a change. Pointers and collections whose fields or elements a caller then reads without the lock: 13 in 20 repositories, 1 a real race and 2 unclear. The others had one goroutine, a value that is complete before others see it, a lock taken in another way, or a new slice each time |
| `wide-directory` | Packages of at least 8 files with two parts of 150 lines or more that do not refer to each other: 38 in 16 of 19 repositories. Of 18 looked at, 4 were worth a split. The others were one subject with independent pieces, such as the frames of a protocol, the forms of a user interface or the encoders of a logger |
| `dependency-for-one-item` | 193 direct dependencies serve one or two names in one file, leaving out tools and tests. Of a sample of 22, 1 could go: one name often stands for a lot of code, such as a driver, a parser or a protocol. With only those left that the standard library replaces, there are 7 in 19 repositories and 6 are right, but 4 of them are `automaxprocs`, and `exptostd` knows `golang.org/x/exp`. A list of modules in `depguard` does the same |
| `log-and-swallow` | Built and removed: 8 findings on 20 repositories, 1 right. With its guards off there were 22 more, and 2 of them real. Whoever logs an error and goes on has mostly decided to |
| `undistinguished-error` | Built and removed: 121 findings on 20 repositories, and of 34 looked at 3 at most were worth a change. A name for an error that nobody asks for yet is ordinary Go style |
| `context-dropped` | Built and removed: 3 of 17 and 10 of 36 findings right on two sets of held-out projects, and about 0.63 with every condition that the judge of the second could think of. Whoever writes `context.Background()` has mostly work that must be finished, outlives the call or serves others too, and no type says so. `contextcheck` and `noctx` cover the simple cases |
| `lock-held-across-blocking` | Built and removed: 4 findings on 20 repositories, 3 of them right by a strict reading, and 1 of 5 on held-out ones. Most locks were there to keep slow calls apart, or whoever waited for them needed the very result. That others only read a field looks the same in both cases |
| `any-with-one-type` | Built and removed: 7 findings on 20 repositories and 7 on ten held-out ones, where none was right, as in the round before. An `any` that has one type so far mostly goes to an encoder, comes from a generator or matches its siblings |
| `test-only-seam` | Package variables of a function type that production code calls and only tests assign: 480 on 19 repositories, 433 of them in five that agents wrote. A clear mark of such code, and still a known idiom: of 36 looked at, 7 were worth a change, and of 15 hooks that are nil in production none. They stand in for processes, terminals and failures that a test cannot have otherwise |
| `undeclared-flag` | A flag that code asks for by name and no command declares. On 48 repositories every such lookup went to a flag that a helper of the project declares |
| `spent-reader` | An `io.Reader` from outside of a function that is retried, so that the second try sends the rest of it. 3 real findings in clickhouse-backup, where an upload can end up empty, and none in 48 repositories |
| `lock-on-return` | A return between `Lock` and `Unlock`. 1 real finding in clickhouse-backup and 1 in 48 repositories, in a copy of code from Go. The other 13 unlocked elsewhere, kept the lock on purpose or had a lock that nobody else sees |
| `canceled-context` | The context of an `errgroup` used after `Wait`, which cancels it. 1 real finding in clickhouse-backup; the others in 48 repositories only recorded a trace with it or used it before |
| `partial-copy` | `T{A: x.A, B: x.B}` with an x of the same type that leaves fields out. 107 in 48 repositories, and those looked at left them out on purpose |
| `unguarded-field` | Built and removed: a field that most code touches under a mutex and some without. 18 of 80 findings on 140 projects were right, and 3 of 17 with maps only. The code does not say which goroutines share a value: the others held the lock further up, ran before anybody else could see the value, or after everybody had left |
| `uneven-copy` | Built and removed: two functions that are equal but for one check. 2 of 42 right. The check mostly belongs to what only one of them handles |
| `unknown-context-key` | A context value that code asks for and nothing stores. All findings on 48 projects were stored by a library or a middleware elsewhere |
| `outside-transaction` | The database itself used where a transaction is open. Nothing left on 48 projects once the harmless cases were out |
| `split-default` | Two defaults for one environment variable: 3 on 48 projects, 1 right |
| `unit-mismatch` | A number of seconds where milliseconds are meant, by names: 2 on 48 projects, none right |
| `incomplete-merge` | Built and removed: a merge or a reset that leaves out a field, like `incomplete-copy`. 1 of 13 right |
| `incomplete-copy` | Built and removed: a function called clone or equal that names all fields of a struct but one or two that matter elsewhere. 5 of 15 right on the last held-out projects, and four of them without an effect so far. A field that must stay behind looks like one that was forgotten. The same between two types, with another place that takes the field over, was right in 14 of 50 |
| `dropped-error` | Built and removed: `_ = f()`, `v, _ := f()` or `return nil` for an error that may matter. 54 of 125 right. Whoever writes this has thought of the error, and whether it matters depends on what a file or a table means to the program. `false-success` and `silent-error` keep the cases in which the code shows the harm, and `errcheck` with `check-blank` finds every `_ =` |
| `single-impl-interface` | Built and removed: an interface with one implementation and no test double. 33 of 45 right at first, then 16 of 45 with a judge who asked for a reason in the code. Most of the wrong ones were seams that a comment, a factory or the neighbours explain, and the right ones were a matter of taste |
| `error-source-erasure` | One part removed: `%v` for an error that a caller asks for. 1 of 13 right on unseen projects, since the error mostly could not get there. What is left is `never-matching-error` |
| `phantom-endpoint` | A web client in the project that calls an endpoint with a word that no Go file has. None in 36 projects with such a client |
| `flag-default` | A flag whose help names another default than the code. 2 in 394 projects |
| `copied-message` | The text of an error or a log that names another function, or that describes the call before it. About 200 and 1,000 candidates in 480 projects: mostly helpers that name their caller, and texts that hold for both calls |
| `go build ./gone` in makefiles and scripts | About 7 real ones in 480 projects. Most candidates run in another directory after a `cd`. A possible part of `phantom-command` |
| Flags and subcommands in the documentation | Built and removed: `ferry --turbo` for a flag that no code knows. 22 of 44 right on unseen projects. Wrappers give flags on to other programs, and libraries make up names |
| Variables in Compose files | Built and removed: a variable for a service that the project builds, which nothing reads. 5 of 10 right on unseen projects |
| Copied fields, arguments, setters, getters and cases | Built and removed from `forgotten-rename`: `SellFee: p.BuyFee` beside `BuyFee: p.BuyFee`. 10 of 53 right on unseen projects. The right ones were real mistakes, but nothing in the code tells them from one value that stands in for another |
| `swapped-arguments` | Built and removed: two values of one type in each other's place, by their names. 7 of 11 and 3 of 9 right, then 13 of 24 in four more checks. The others were exchanged on purpose, or used one word for two things |
| `unfinished-writer` | Built and removed: a writer, archive, transaction or `errgroup` without its last step. 12 of 25 right in five checks, and one finding in about 200 projects. The others kept a stream open, wrote the end by hand or had a group that nobody has to wait for |
