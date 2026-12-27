package rules

import (
	"fmt"
	"slices"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// opposites are words for the two ends of something. Code that goes the other way swaps them on
// purpose: a rollback renames the new path to the old one, a reply goes from dst to src, and a
// picture on its side is as wide as it was high.
var opposites = [][]string{
	{"from", "to"}, {"src", "source", "origin", "dst", "dest", "destination", "target", "backup"}, {"subject", "object"}, {"old", "new", "prev", "previous", "next", "current", "latest"},
	{"left", "right"}, {"lhs", "rhs"}, {"start", "end", "begin", "finish", "stop"}, {"first", "last", "second"},
	{"before", "after"}, {"parent", "child"}, {"min", "max"}, {"low", "high", "lo", "hi"}, {"local", "remote"},
	{"departure", "arrival"}, {"in", "out"}, {"input", "output"}, {"original", "expected", "actual", "want", "got"}, {"upper", "lower"}, {"outer", "inner"},
	{"width", "height"}, {"row", "rows", "col", "cols", "column", "columns"},
}

// swappedArguments reports calls such as net.JoinHostPort(port, host).
func swappedArguments(c *context) []*diag.Finding {
	var out []*diag.Finding
	// The same exchange in several calls is how the function is meant, whatever its parameters are called.
	type exchange struct {
		callee string
		params [2]string
	}
	calls := map[exchange]int{}
	for _, pkg := range c.Sorted() {
		for i := range pkg.Swaps {
			calls[exchange{pkg.Swaps[i].Callee, pkg.Swaps[i].Params}]++
		}
	}
	for _, pkg := range c.Sorted() {
		times := map[string]int{}
		for i := range pkg.Swaps {
			s := &pkg.Swaps[i]
			if s.Return || s.Explained || calls[exchange{s.Callee, s.Params}] > 1 || !maintained(pkg, s.Pos.File) || reversible(s.Params) || slices.ContainsFunc(words(lastName(holder(pkg, s.From))), turnsAround) {
				continue
			}
			key := fmt.Sprintf("%s %s %s %s", holder(pkg, s.From), s.Callee, s.First, s.Second)
			times[key]++
			f := &diag.Finding{
				Key: fmt.Sprintf("%s %d", key, times[key]), At: program.Place(pkg, s.Pos),
				Evidence: []string{fmt.Sprintf("both parameters have the type `%s`, so the compiler does not notice", c.Short(s.Type))},
				Fix:      fmt.Sprintf("swap the two: `%s` goes to `%s`, and `%s` to `%s`", s.Second, s.Params[0], s.First, s.Params[1]),
				LegitIf:  "the call exchanges the two on purpose",
			}
			callee := s.Callee
			if s.Func != facts.None {
				id := pkg.ID(s.Func)
				callee = c.Display(id)
				f.Evidence = append(f.Evidence, c.declPlace(id)+": `"+callee+"`")
			}
			f.Message = fmt.Sprintf("`%s` gets `%s` for its parameter `%s`, and `%s` for `%s`", callee, s.First, s.Params[0], s.Second, s.Params[1])
			out = append(out, f)
		}
	}
	return out
}

// turnsAround finds the words of functions that go the other way on purpose.
func turnsAround(word string) bool {
	return slices.Contains([]string{"inverse", "invert", "reverse", "reversed", "swap", "swapped", "symmetric", "transpose", "mirror", "flip", "undo", "restore", "rollback", "rearm"}, word)
}

// maintained tells whether a file is production code of the project, for facts that belong to
// no symbol.
func maintained(pkg *program.Package, file int32) bool {
	return !pkg.TestSupport && !pkg.Files[file].Copied
}

// holder names the function that some code is in.
func holder(pkg *program.Package, from facts.Key) string {
	if from == facts.None {
		return pkg.Path + ".init"
	}
	return pkg.Keys[from]
}

// reversible tells whether two parameters are the ends of one thing, or have names that say
// too little: one letter, or the same word with another number.
func reversible(params [2]string) bool {
	first, second := words(params[0]), words(params[1])
	only := func(own, other []string) []string {
		return slices.DeleteFunc(slices.Clone(own), func(w string) bool { return slices.Contains(other, w) })
	}
	x, y := only(first, second), only(second, first)
	// Two of a kind: `y.sameAs(y, x)` turns the question of `x.sameAs(x, y)` around.
	short := func(w string) bool { return len(w) <= 2 && w != "id" || w == "other" }
	if len(x)+len(y) == 0 || slices.ContainsFunc(x, short) || slices.ContainsFunc(y, short) {
		return true
	}
	return slices.ContainsFunc(x, func(v string) bool {
		return slices.ContainsFunc(y, func(w string) bool { return opposite(v, w) })
	})
}

// opposite compares two words, also those with a common end such as oldpath and newpath.
func opposite(v, w string) bool {
	n := 0
	for n < min(len(v), len(w)) && v[len(v)-1-n] == w[len(w)-1-n] {
		n++
	}
	return slices.ContainsFunc(opposites, func(ends []string) bool {
		return slices.Contains(ends, v) && slices.Contains(ends, w) || slices.Contains(ends, v[:len(v)-n]) && slices.Contains(ends, w[:len(w)-n])
	})
}
