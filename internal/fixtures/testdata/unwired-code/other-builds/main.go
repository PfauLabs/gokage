// Command term has files that this run does not check: they are for another system, behind a
// tag, in a module of its own, or no Go code. What they can use of the names in them is not
// reported.
package main

import (
	"fmt"
	"html/template"
	"os"

	"example.com/term/internal/keys"
)

type page struct{ rows []string }

// Rows is named in page.tmpl.
func (p page) Rows() []string { return p.rows }

// Columns is named nowhere.
func (p page) Columns() int { return 1 }

func main() {
	t, err := template.ParseFiles("page.tmpl")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	keys.Read()
	if err := t.Execute(os.Stdout, page{rows: os.Args[1:]}); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

// ttyName is used on Plan 9.
func ttyName() string { return "/dev/cons" }

// tracePath is used with -tags trace.
func tracePath() string { return "trace.out" }

// bell is used by nobody. A file of another package, which cannot see it, has the word, and so
// does the template, which cannot call a function.
func bell() string { return "\a" }
