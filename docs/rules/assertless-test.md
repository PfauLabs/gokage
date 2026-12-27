# `assertless-test`

**Profile:** architecture · **Severity:** warning · **Category:** Hollow tests

Reports tests that pass whatever the code returns. They run it, perhaps log the result, and compare nothing. In a list of passed tests they look like all others, and coverage counts them.

## What it catches

- A test in which nothing can call `t.Error`, `t.Fatal` or `t.Fail`, helpers, subtests and function literals included.
- Tests that log a difference with `t.Logf` and do not report it.

gokage follows the test through all code for tests. If the test, or something that stands for it, goes to a function that gokage does not know, such as `assert.Equal` or `slogtest.Run`, the test can fail there and is silent.

## Example

```go
func TestStrip(t *testing.T) {
	for in, want := range map[string]string{"2009/01/23 foo": "foo", "foo": "foo"} {
		t.Run(in, func(t *testing.T) {
			if got := Strip(in); got != want {
				t.Logf("Strip(%q) = %q; want %q", in, got, want)
			}
		})
	}
}
```

```text
warning[assertless-test]: `TestStrip` checks nothing: only a panic can make it fail
  --> internal/lines/lines_test.go:16:6
   |
16 | func TestStrip(t *testing.T) {
   |      ^^^^^^^^^
   = evidence: it runs `internal/lines.Strip`, and nothing it calls can fail the test
   = fix: in `TestStrip`, compare what the code gives with what it should give, and call `t.Errorf` if they differ; or delete the test
   = legit if: it is enough that the code runs to the end (a comment in the test that says so, as in `must not panic`, silences the rule too); then add `//gokage:ignore assertless-test <reason>`
```

## How to fix

Compare the result with what it should be. If the test is only there to show that nothing panics, say so in a comment or in its name.

## What is left alone and limits

- **Tests that say what they are for.** A word such as panic, crash, race, leak, deadlock, compile, smoke, coverage or no-op in the name, a comment or a string of the test, or one such as safe, twice, repeatable, stress, robust or unsupported in the name or a comment. About one in eight of the tests that this hides should be looked at too.
- **Races and deadlocks.** Tests that start goroutines, read from channels or wait for a `sync.WaitGroup`. They fail under `-race`, or never end.
- **Loops that wait**, with `time.Sleep` in them and a condition. They never end if nothing happens.
- **Tests of a guard.** The last call goes to a function of the project that returns nothing, and gets a `nil`, or the name of the test says that something is missing, unknown or not there. Only a panic could show that the guard is gone.
- **Tests for the compiler**, with a line such as `var _ io.Reader = (*T)(nil)`.
- **Tests that are switched off** with `t.Skip` as a statement of its own, and empty ones.
- **Tests that people run by hand**, which ask for a variable of the environment or for a flag, as in `if !*results { t.Skip() }`.
- **Code that ends the program.** A test that calls `main`, or another function with `os.Exit` or `log.Fatal` in it, fails with it. gokage does not look further than that function.
- **Helpers that panic.** `must.Do(err)` and functions for tests that panic on purpose check something. `log.Fatal` in a test does too.
- **Functions that say it with a panic.** If a function of the project returns nothing and panics on purpose, itself or in a function that it calls, a test that only calls it does check something.
- **Tests that fill a variable** of the test file. Another test looks at it.
- **Files below `example` or `examples`.** People run them to see what they print.
- **Mocks that keep the test**: a variable or a literal of a type of the project with a `*testing.T` or the like in a field. The mock can end the test when it is called in another way than expected.
- **Assertions that do not get the test**, such as those of goconvey and gomega. The list `tests.failing` takes more, see [the configuration](../configuration.md#models).
- **Tests that `t.Run` gets from a variable.** What they check is written elsewhere. If the variable is a parameter of a helper, gokage looks at the functions that the helper gets.
- **Checks that cannot fail**, such as `if got == nil && got != nil`, are not seen: a call of `t.Error` anywhere on the way is enough.
- **Tests without any production code** belong to [`mock-only-test`](mock-only-test.md), also when they check nothing.
- **Examples, benchmarks and fuzz targets** are not looked at.

## When the finding is wrong

It is enough that the code runs to the end. Say why:

```go
//gokage:ignore assertless-test <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file assertless-test <reason>` covers the whole file.
