# `repeated-logic`

**Profile:** architecture · **Severity:** warning · **Category:** Copies

Reports functions that differ in a few places, and blocks of code that occur in several places. Whoever changes one of them has to know about the others, and nothing says so. [`duplicate-body`](duplicate-body.md) has the functions that differ in nothing.

## What it catches

**Functions with the same statements** that name different things in up to three places: a literal, a constant, a variable, a field or a function. A place where they call copies of the same helper does not count. A function that differs counts twice, because it needs a parameter of a function type.

| Functions | Expressions and statements | More for each place |
|---|---:|---:|
| Two | 50 | 15 |
| Three and more | 35 | 10 |

Smaller functions were reported for a while. Of 47 judged findings about them 34 were worth a change, too few to keep them.

**Blocks**: statements in a row that are the same in several functions, or several times in one. Only the names of variables may differ, and the places may call copies of the same helper. One of the statements is a loop or a condition. A block has at least 7 lines and 70 expressions and statements, gets and returns at most 6 variables, and returns no more than 3. With 30 lines or more the variables do not count: they fit into a struct. From 50 expressions and statements on, a block is reported if a function would save 12 lines and return one variable at most.

## Example

```go
// Orders lists the orders.
func (s *Store) Orders() ([]string, error) {
	data, err := os.ReadFile(filepath.Join(s.Dir, "orders.txt"))
```

```text
warning[repeated-logic]: `internal/shop.Store.Invoices`, `internal/shop.Store.Orders` differ in 1 place only
  --> internal/shop/files.go:42:17
   |
42 | func (s *Store) Invoices() ([]string, error) {
   |                 ^^^^^^^^
   = evidence: here: `internal/shop.Store.Invoices`
   = evidence: internal/shop/files.go:18:17: `internal/shop.Store.Orders` has `"orders.txt"` for `"invoices.txt"`
   = fix: write the code once, in a function that takes what differs (here `"invoices.txt"`), and call it from each of them
   = legit if: the functions are about to go different ways, so that a shared one would need a switch for each caller; then add `//gokage:ignore repeated-logic <reason>`
```

A block:

```text
warning[repeated-logic]: `internal/shop.Store.Cancel`, `internal/shop.Store.Ship` repeat the same 13 lines
  --> internal/shop/orders.go:39:2
   |
39 |     path := filepath.Join(s.Dir, order+".txt")
   |     ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
   = evidence: here: lines 39 to 51 of `internal/shop.Store.Cancel`
   = evidence: internal/shop/orders.go:14:2: lines 14 to 26 of `internal/shop.Store.Ship`
   = fix: move the lines into a function that takes `s`, `order` and returns `path`, `left`, and call it from each place; its result has to say when the caller returns
   = legit if: the places are about to go different ways, so that a shared function would need a switch for each caller; then add `//gokage:ignore repeated-logic <reason>`
```

## How to fix

- Write the code once, in a function that takes what differs, and let the others call it. Often one of them has the parameter already, and the finding says so.
- For a block, the finding lists the variables that go in and out. If the block returns from the function around it, the new function has to say so, most often with an error.
- If a good name for the function does not come to mind, the code may be the same by chance. Then leave it.

## What is left alone and limits

- Tests, generated files and [code of others](../rules.md#files-without-findings).
- Files that only some build configurations include.
- Functions whose doc comment says that they are a copy on purpose, such as "keep in sync with".
- Packages of different versions, commands below directories such as `scripts/`, and code of different modules, as for [`duplicate-body`](duplicate-body.md). Stages with other names, such as `experimental` and `stable`, are not recognized.
- **Examples**, in a directory `example` or `examples`.
- Mirror images, in which one function has left where the other has right.
- Code that differs in a type. It would need type parameters. Only the receivers of two methods may have different types.
- Blocks with a `defer`, or with a `break` or `continue` that means a loop around them.
- Code that is repeated for speed gets a finding, too.
- A field that one function sets in a struct literal and the other does not.
- One more statement in the middle, or another order, makes the code different. So does a value that one place has in a variable and the other computes in place.
- The variables that go in and out come from the order of the code. An error is not listed, and neither is a change through a pointer.

## When the finding is wrong

The places are about to go different ways, so that a shared function would need a switch for each caller:

```go
//gokage:ignore repeated-logic <reason>
```

Write it above the function or the first line of the block. `//gokage:ignore-file repeated-logic <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
