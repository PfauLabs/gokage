# `unwired-code`

**Profile:** slop · **Severity:** error · **Category:** Dead & hollow layers

Reports production code that no production code reaches: nobody uses it, or only tests do. Such code compiles and passes its tests, and readers take it for part of the program. gokage follows the uses through the whole module or workspace, so exported names count too when nobody outside can import them.

## What it catches

- Functions, methods, types, variables and constants that nothing uses.
- Code that only tests use. The finding counts the test references and names the first one.
- Dead code that keeps other code busy. A function together with everything that only it calls is one finding, and so are functions that only call each other.
- Methods that no interface asks for. A method counts as used when its type becomes an interface value somewhere and has all methods of an interface that asks for this one, be it of the project, the standard library or a dependency.
- Types that code asks for and nobody makes, such as a message with a `case` in a type switch and no place that sends it. The finding names the switch.
- Helpers for tests that no test uses.
- The constant of a group that has lost its last user while all the others are in use, if its name starts with another word than theirs.

A declaration such as `var _ = helper` keeps the compiler quiet and is not a use. `var _ I = T{}` is no use of `T` either, but if `T` is used elsewhere, the methods that `I` asks for stay.

## Example

```go
// Remove has a test and no user.
func (c *Cart) Remove(name string) { delete(c.items, name) }
```

```text
error[unwired-code]: `internal/cart.Cart.Remove` is only used by tests (1 test reference)
  --> internal/cart/cart.go:27:16
   |
27 | func (c *Cart) Remove(name string) { delete(c.items, name) }
   |                ^^^^^^
   = evidence: 1 test reference and no production use; the first is at internal/cart/cart_test.go:8:4
   = fix: delete `internal/cart.Cart.Remove`, or move it into a _test.go file if the tests need it; or call it from production code
   = legit if: `internal/cart.Cart.Remove` is used where gokage cannot see, such as by reflection, through a plugin or in another build configuration; then add `//gokage:ignore unwired-code <reason>`
```

## How to fix

- Delete the code, and change the tests that use it.
- Or call it from the place it was written for.
- If only tests of its own package use it and they need it, move it into a `_test.go` file. The finding offers that when it is possible.
- Code that two dead functions share is named under neither of them. It is found when both are gone.
- `gokage fix` deletes what nothing uses, tests included, with doc comments and imports that are no longer needed. It keeps a deletion only if the project still compiles. Code that tests use is left for a person, and so is a variable whose initializer calls a function that may do more than give a value.

## What is left alone and limits

- **Public API.** Exported names of packages that other modules can import are not reported. A note says how many of its functions and types have no use here. If nobody imports the module, set `public = "none"` under [`[api]`](../configuration.md#public-api): then they are reported as well.
- **Generated files and code of others** get no findings, see [the rules page](../rules.md#files-without-findings). What they use counts as used.
- **What the tests of another package use.** It cannot move to a `_test.go` file, where that package would not see it. Dead code with such a test stays hidden.
- **Templates.** Exported helpers with tests, in a module whose path says starter, template, boilerplate, scaffold or skeleton. They are for the projects that start from it.
- **Help for tests**, as long as a test uses it: functions that take a type of package `testing`, names and files with a word such as test, mock, fake, stub, dummy, noop or spy, and comments such as "for tests". What this code uses is not reported either.
- **Getters for tests.** A method that only returns a field, and that a test calls on a type in use. The test would have to name the field instead.
- **Mocks.** In a type whose name says mock or fake, a method that sets what another method gives back.
- **Packages that only tests import**, whether or not a test uses the code. The comment of a package can say so, too, when it starts with "Package".
- **Code that says so itself.** A comment such as "unused for now", "not used yet", "TODO: use", "unused; retained for debugging" or "serves only as documentation" keeps the declaration below it, and so does `//nolint:unused`. "Finds a port that is not used yet" is about something else and does not.
- **What every package of a kind declares.** If five packages have an exported function, variable or constant with the same name and type, and one of them is used, the others are there by custom, such as `func Resource(string) schema.GroupResource` in the packages of an API.
- **Methods that a type needs to fit an interface**, also when only a test or `var _ I = T{}` turns it into one.
- **Constants in a group** are not reported, apart from the case above, because lists of constants are often complete on purpose. The same goes for three or more variables of one type in a group that at least a test uses, unless they are errors. Two variables declared in one line are not reported either. What these lists use stays with them. A type that nothing but its own constants names is reported, and the constants are named with it.
- **Aliases in a list.** In a file that hands on the types of another package, an alias that nobody uses stays as long as another one is used.
- **Fields and methods of interfaces** are not checked by this rule.
- **One build configuration.** Files for another system or behind a tag, and those of nested modules, are not type-checked. gokage collects the names in them. A declaration with such a name is not reported if the file could use it: it is in the same package, or the file imports the package, or, for a method, a package that leads there. A name in assembly counts for its own package, and one in a template for exported methods. A common name can still hide a dead method this way.
- **Methods by name.** For interfaces in dependencies, names and numbers of parameters and results are compared, and methods of interfaces that they embed are left out. A dead `Close` or `String` may be missed.
- **Methods of errors.** `Error`, `Is`, `As` and `Unwrap` count as used when their type is.
- **Reflection.** gokage knows some libraries that call methods by their names: kong, Wails and `net/rpc`. The list [`values.callers`](../configuration.md#models) takes more. It also keeps the methods that an interface of a library asks for if the type embeds another type of that library, as the schemas of ent do. Any other method that is looked up by name, as with `reflect.Value.MethodByName`, looks unused. So does one of a value that a function of the project keeps before it goes to `net/rpc`.

## When the finding is wrong

The code is used where gokage cannot see, such as by reflection, through a plugin or in another build configuration. Say how in the reason:

```go
//gokage:ignore unwired-code <reason>
```

Write it above the line, at its end, or in the doc comment of the declaration. `//gokage:ignore-file unwired-code <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
