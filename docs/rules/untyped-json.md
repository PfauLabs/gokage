# `untyped-json`

**Profile:** experimental · **Severity:** warning · **Category:** Untyped data

Reports data that is decoded into a `map[string]any` and then read by fixed keys only. Each key needs a type assertion and an answer to what happens if it fails. A struct says the same in one line, and the decoder reports wrong types.

## What it catches

A variable of type `map[string]any` or `[]map[string]any`, local or of a package, that

- a decoder for JSON, YAML or TOML fills,
- the code reads by three or more constant keys, each with an assertion to one type, and
- is used for nothing else.

Keys of nested maps count: `answer["wind"].(map[string]any)["speed"].(float64)` is `wind.speed`, and `stations[].name` is a key of the maps in a list. gokage follows the map into functions of the project that get it as an argument, and a variable of a package into all functions that use it.

## Example

```go
var answer map[string]any
if err := json.Unmarshal(data, &answer); err != nil {
	return err.Error()
}
place, _ := answer["place"].(string)
wind, ok := answer["wind"].(map[string]any)
```

```text
warning[untyped-json]: `internal/weather.Report` decodes into `answer`, and the code only reads 3 fixed keys of it
  --> internal/weather/weather.go:12:6
   |
12 |     var answer map[string]any
   |         ^^^^^^
   = evidence: `encoding/json.Unmarshal` fills it
   = evidence: the keys are `place`, `wind`, `wind.speed`
   = fix: decode into a struct with these fields, and drop the type assertions
   = legit if: the data comes in several shapes, so that no struct fits all of them; then add `//gokage:ignore untyped-json <reason>`
```

## How to fix

Decode into a struct with a field for each key, and with structs for nested objects. Pointers or `json.RawMessage` tell a missing value from an empty one. Note that the decoder then fails if a value has the wrong type, where the assertions went on without it.

## What is left alone and limits

- **Open data.** The rule is silent when the code ranges over the map, reads a key that is not constant, changes the map, stores or returns it, compares the number of its keys, or passes it to a function that reads no fixed key of it. For nested maps only the first two count, and `append`: apart from that they can be a field of type `map[string]any`.
- **Maps that nobody decodes here,** such as a parameter whose callers are unknown, and those from a decoder that gokage does not know. More decoders can be named under [`decoding.maps`](../configuration.md#models).
- **Helpers that others use too.** If the map goes to a function that also gets maps which no decoder has filled in its caller, a struct would not do for all of them.
- **Keys that may be missing.** `_, ok := m["key"]`, or code that tells a missing value from one of another type. A struct says neither.
- **A second try.** The code has decoded the same data into something else before, and the map takes what did not fit.
- **Several shapes.** The code looks for the same two names in an object and in one inside of it, or for one name in three such places.
- **Code that says it is lenient:** a comment at the decoder or that of the function speaks of a lenient or tolerant reading, of a best effort or of shapes.
- **Helpers whose other callers need a map,** because they change it, keep it or read other keys.
- **Values of several types.** One key that is asserted to two types, goes into a type switch, or reaches other code without an assertion makes the rule silent about the whole map. Printing it with a function such as `fmt.Println` does not.
- **Keys that say nothing about a type** do not count: those that are only compared or tested for presence, and those that are no name, such as the path of a package.
- **Several objects that share one map**, each with keys of its own, get a finding, although a struct with all fields may read worse.
- **Maps in fields of a struct** are not followed, nor a variable that another package uses.
- Findings are rare: 10 in 20 projects, 6 of them in one.
- Tests, packages for tests, generated files and [code of others](../rules.md#files-without-findings).

## When the finding is wrong

The data comes in several shapes, so that no struct fits all of them:

```go
//gokage:ignore untyped-json <reason>
```

Write it above the line or at its end. `//gokage:ignore-file untyped-json <reason>` covers the whole file. A comment without a reason does nothing, and gokage says so.
