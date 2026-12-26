# `mock-only-test`

**Profile:** architecture · **Severity:** warning · **Category:** Hollow tests

Reports tests that no change of the production code can break. They set the fields of a struct and read them again, ask a mock for what they have put into it, or test a copy of the logic that lives in the test file.

## What it catches

- A test that calls nothing but mocks, helpers for tests and the standard library.
- A test that only fills in a struct of the project and compares its fields.

The finding lists the code for tests that the test uses.

## Example

```go
type mockStore struct{ orders map[int]Order }

func (m *mockStore) Get(id int) (Order, error) { return m.orders[id], nil }

func TestStoreGet(t *testing.T) {
	var s Store = &mockStore{orders: map[int]Order{1: {Total: 5}}}
	if o, err := s.Get(1); err != nil || o.Total != 5 {
		t.Fatal(o, err)
	}
}
```

```text
warning[mock-only-test]: `TestStoreGet` runs no production code of the project
  --> internal/shop/shop_test.go:18:6
   |
18 | func TestStoreGet(t *testing.T) {
   |      ^^^^^^^^^^^^
   = evidence: all that it uses is code for tests: `internal/shop.mockStore`
   = fix: in `TestStoreGet`, call the production code that the test is about; or delete the test
   = legit if: the test is about code for tests, or about a library that the project relies on; then add `//gokage:ignore mock-only-test <reason>`
```

## How to fix

Call the production code that the test is about, with the mock behind it if need be. If a copy of the logic is in the test, export or move the original so that the test can reach it. If nothing is left to test, delete the test.

## What is left alone and limits

- **Everything that touches production code**: functions, methods, constants, variables, and types with methods. A test that does so by accident and checks something else is missed.
- **Tests of the test kit.** Helpers that other tests use as well may have tests of their own. Mocks do not count as helpers.
- **Tags and reflection.** Tests that encode or decode a type, or look at it with `reflect`.
- **Files and programs.** Tests that read a file, run a command or send a request can check the production code that way.
- **The path of the module in a string**, and the runner of testscript. The test builds or runs the project as a program.
- **Code that a library calls.** A package registers itself in an `init` function, as with `sql.Register`, and the test uses the same library. A test of a variable that `init` sets in a library is reported, although it should not be.
- **Libraries that the production code uses.** Such a test pins down what the project relies on. About half of the tests that this hides should be looked at too.
- **Generated code for tests**, whose test is about the generator.
- **Tests that are switched off, that people run by hand, or that are for the compiler**, as with [`assertless-test`](assertless-test.md).
- **Suites** such as those of Ginkgo, whose tests are not functions.

## When the finding is wrong

The test is about code for tests, or about a library that the project relies on. Say why:

```go
//gokage:ignore mock-only-test <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file mock-only-test <reason>` covers the whole file.
