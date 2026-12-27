# `swapped-arguments`

**Profile:** experimental · **Severity:** warning · **Category:** Calls

Reports two values that stand in each other's place: each has the name of the parameter, the result, the column or the key that the other one goes to. If both have the same type, the compiler accepts it, and the program does the wrong thing.

## What it catches

- **Arguments.** `place(customerID, shopID)` for `func place(shopID, customerID string)`. The function may belong to the project, to a library or to the standard library.
- **Results.** `wood, glass := parts()` for `func parts() (glass, wood string)`, and `return tax, net` in a function with the results `(net, tax int)`. If the function itself returns them the wrong way round, only that is reported, and not every call.
- **Columns of a query.** `db.Exec("INSERT INTO loans (room, title) VALUES (?, ?)", title, room)`, the same with `WHERE room = $1 AND title = $2`, and `Scan(&title, &room)` after `SELECT room, title FROM loans`. The query has to be a constant text in the call, or in a variable that the function sets once.
- **Names in a text.** `slog.Info("lent", "room", title, "title", room)`, `zap.String("room", title)` beside `zap.String("title", room)`, and `fmt.Printf("room=%s title=%s", title, room)`.

Both places have to be of the same type. A value goes by the name of its variable, field or method without arguments, also inside of a conversion, `strings.TrimSpace(name)` or `&name`. For a field or a method the owner counts too: `shop.ID` and `shop.GetID()` are an `ID` and a `shopID`, and so is the ID of any value of type `Shop`. Upper and lower case do not matter, nor do underscores.

## Example

```go
host, port := "localhost", "8080"
fmt.Println(net.JoinHostPort(port, host))
```

```text
warning[swapped-arguments]: `net.JoinHostPort` gets `port` for its parameter `host`, and `host` for `port`
  --> main.go:14:31
   |
14 |     fmt.Println(net.JoinHostPort(port, host))
   |                                  ^^^^
   = evidence: both parameters have the type `string`, so the compiler does not notice
   = fix: swap the two: `host` belongs to `host`, and `port` to `port`
   = legit if: the code exchanges the two on purpose; then add `//gokage:ignore swapped-arguments <reason>`
```

## How to fix

Put the two in the right order. If the code is right and the declaration has the two names the wrong way round, change the declaration.

## What is left alone and limits

- **The two ends of something.** `rename(newPath, oldPath)` takes a change back, and a reply goes from `dst` to `src`. Names with words such as from and to, old and new, left and right, origin and destination, parent and child, key and value, request and response, or width and height are not reported. The rule misses the mistakes among them.
- **Fields of a struct,** as in `Order{CustomerID: shopID, ShopID: customerID}`. Code that builds the other end of something does this on purpose: of 14 such findings in real projects none was right.
- **A way back.** If the same function also calls the same function with the two names in the right order, the other call returns to where it began. A call that is wrong beside a right one is missed.
- **Functions that turn something around**, by a word such as inverse, reverse, swap, mirror, undo or restore in their names.
- **A function that calls itself or its counterpart** with the two exchanged, as `fromLocal` calls `toLocal`.
- **A query that goes to a function with a parameter for each value.** Such a function may have an order of its own. Only values for `args ...any` are compared with columns.
- **The same exchange in several calls.** Then the function is meant that way, and its parameters have misleading names.
- **A comment** at the place, and a comment of the function with a word such as swapped, reversed, opposite or mirrored.
- **Questions.** `olderThan(want, have)` asks the other way round. Functions that give one bool are not reported.
- **A name that only adds a word to the other,** as `name` and `displayName`, or `tile` and `groupTile`. Whoever hands one on in place of the other may well mean it. Columns and keys are still compared.
- **Two of a kind,** as `ownerUserId` and `contactUserId`. What holds for one side is often written down for the other side too.
- **Names that say little:** one or two letters such as `rn` and `rm`, or two names that differ in a number.
- **One name out of two.** An argument with the name of another parameter is not enough.
- **Results that have no names.**
- Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).

## When the finding is wrong

The code exchanges the two on purpose, or the caller uses the same words for something else: `link` for the text that a link holds, or `dep` for what depends on the other one. The rule goes by names alone and cannot see that, which is why it is experimental.

```go
//gokage:ignore swapped-arguments <reason>
```

Write it above the line or at its end. `//gokage:ignore-file swapped-arguments <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
