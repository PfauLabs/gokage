// Command report prints a table.
package main

import "fmt"

func main() { fmt.Println(cell("total", 8), len(formats)) }

// cell is alive, so the finding about oldTable does not list it.
func cell(s string, width int) string { return fmt.Sprintf("%-*s", width, s) }

// oldTable is the head: nothing uses it, and it is the only user of the functions below.
func oldTable(rows [][]string) string {
	return top(rows) + left(rows) + right(rows) + bottom(rows) + cell("", 1)
}

func top(rows [][]string) string    { return corner() + line(len(rows)) + corner() }
func bottom(rows [][]string) string { return corner() + line(len(rows)) + corner() }
func left(rows [][]string) string   { return bar(len(rows)) }
func right(rows [][]string) string  { return bar(len(rows)) }
func corner() string                { return "+" }
func bar(n int) string              { return repeat("|", n) }
func line(n int) string             { return repeat("-", n) }

func repeat(s string, n int) string {
	out := ""
	for range n {
		out += s
	}
	return out
}

// csvTable has a test. quote stays, because register needs it.
func csvTable(rows [][]string) string {
	out := ""
	for _, row := range rows {
		for _, field := range row {
			out += quote(field) + ","
		}
		out += "\n"
	}
	return out
}

func quote(s string) string { return fmt.Sprintf("%q", s) }

// column is a dead type. Its methods are not findings of their own.
type column struct{ width int }

func (c column) pad(s string) string { return pad(s, c.width) }
func (c column) empty() string       { return c.pad("") }

func pad(s string, n int) string { return fmt.Sprintf("%*s", n, s) }

// odd and even only use each other. Deleting one of them alone would not compile.
func even(n int) bool { return n == 0 || odd(n-1) }

func odd(n int) bool { return n != 0 && even(n-1) }

// spare is named once, by a declaration that keeps the compiler quiet and goes with it.
func spare() string { return "" }

var _ = spare

// encode has no test itself, but the test calls escape, which nothing else uses.
func encode(s string) string { return escape(s) }

func escape(s string) string { return fmt.Sprintf("%+q", s) }

// registered is a name that nobody reads. The call that gives it a value has an effect, so
// gokage does not offer to delete it by itself.
var registered = register("csv", quote)

var formats = map[string]func(string) string{}

func register(name string, f func(string) string) bool {
	formats[name] = f
	return true
}

// width is dead. Its value comes from start, which does something, so the two do not go by
// themselves.
func width() int { return started }

var started = start()

func start() int {
	formats["none"] = nil
	return len(formats)
}

// first and second share a helper. Neither can take it along, so neither names it. It is
// found when both are gone.
func first() int { return shared() + onlyFirst() }

func second() int { return shared() * 2 }

func shared() int { return deeper() }

func deeper() int { return 4 }

func onlyFirst() int { return 5 }

// shade is a type that only its constants name.
type shade int

const (
	light shade = 1
	dark  shade = 2
)

func (s shade) name() string { return "shade" }
