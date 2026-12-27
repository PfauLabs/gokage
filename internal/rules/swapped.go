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
	{"subject", "reply"}, {"request", "response", "reply", "req", "resp"}, {"sender", "receiver", "recipient"}, {"key", "value", "val"}, {"numerator", "denominator"},
	{"client", "server"}, {"buyer", "seller"}, {"base", "quote"}, {"ask", "bid"}, {"caller", "callee"}, {"debit", "credit"}, {"width", "height"}, {"row", "rows", "col", "cols", "column", "columns"},
	// The first letters of rnonce and wnonce, sport and dport, xpos and ypos.
	{"r", "w"}, {"s", "d"}, {"x", "y"}, {"l", "r"},
}

// swappedArguments reports calls such as net.JoinHostPort(port, host).
func swappedArguments(c *context) []*diag.Finding {
	var out []*diag.Finding
	// The same exchange in several calls is how the function is meant, whatever its parameters are called.
	type exchange struct {
		kind    facts.SwapKind
		callee  string
		targets [2]string
	}
	of := func(s *facts.Swap) exchange { return exchange{s.Kind, s.Callee, s.Targets} }
	calls := map[exchange]int{}
	misnamed := map[string]bool{} // functions that return their results in the other order themselves
	for _, pkg := range c.Sorted() {
		for i := range pkg.Swaps {
			calls[of(&pkg.Swaps[i])]++
			misnamed[pkg.Swaps[i].Callee] = misnamed[pkg.Swaps[i].Callee] || pkg.Swaps[i].Kind == facts.ToResults
		}
	}
	for _, pkg := range c.Sorted() {
		times := map[string]int{}
		for i := range pkg.Swaps {
			s := &pkg.Swaps[i]
			if s.Return || s.Asks || s.Explained || s.Kind == facts.OfResults && misnamed[s.Callee] || declared(s.Kind) && calls[of(s)] > 1 || !maintained(pkg, s.Pos.File) || reversible(s.Targets, declared(s.Kind)) || s.Kind == facts.ToParams && wayBack(pkg, s) || slices.ContainsFunc(words(lastName(holder(pkg, s.From))), turnsAround) {
				continue
			}
			key := fmt.Sprintf("%s %s %s %s", holder(pkg, s.From), s.Callee, s.First, s.Second)
			times[key]++
			w := swapWords[s.Kind]
			f := &diag.Finding{
				Key: fmt.Sprintf("%s %d", key, times[key]), At: program.Place(pkg, s.Pos),
				Evidence: []string{fmt.Sprintf("both %s have the type `%s`, so the compiler does not notice", w.many, c.Short(s.Type))},
				Fix:      fmt.Sprintf("swap the two: `%s` belongs to `%s`, and `%s` to `%s`", s.Second, s.Targets[0], s.First, s.Targets[1]),
				LegitIf:  "the code exchanges the two on purpose",
			}
			callee := s.Callee
			if s.Func != facts.None {
				id := pkg.ID(s.Func)
				callee = c.Display(id)
				f.Evidence = append(f.Evidence, c.declPlace(id)+": `"+callee+"`")
			}
			f.Message = fmt.Sprintf(w.message, callee, s.First, s.Targets[0], s.Second, s.Targets[1])
			out = append(out, f)
		}
	}
	return out
}

// declared: the names are those of a function, which may have been given for another use than that of the call.
func declared(kind facts.SwapKind) bool { return kind <= facts.ToResults }

// swapWords has the words for each kind of swap.
var swapWords = map[facts.SwapKind]struct{ many, message string }{
	facts.ToParams:  {"parameters", "`%s` gets `%s` for its parameter `%s`, and `%s` for `%s`"},
	facts.OfResults: {"results", "`%s` is called with `%s` for its result `%s`, and `%s` for `%s`"},
	facts.ToResults: {"results", "`%s` returns `%s` as its result `%s`, and `%s` as `%s`"},
	facts.ToNames:   {"values", "`%s` gets `%s` under the name `%s`, and `%s` under `%s`"},
	facts.ToColumns: {"values", "`%s` gets `%s` for the column `%s`, and `%s` for `%s`"},
}

// turnsAround finds the words of functions that go the other way on purpose.
func turnsAround(word string) bool {
	return slices.Contains([]string{"inverse", "invert", "reverse", "reversed", "swap", "swapped", "symmetric", "transpose", "mirror", "flip", "undo", "restore", "rollback", "rearm"}, word)
}

// wayBack: the function calls itself with the two exchanged, or its counterpart, as fromChecked calls toChecked.
func wayBack(pkg *program.Package, s *facts.Swap) bool {
	if s.From == facts.None || s.From == s.Func {
		return s.From != facts.None
	}
	own, other := words(lastName(pkg.Keys[s.From])), words(lastName(s.Callee))
	if len(own) != len(other) || len(own) < 2 {
		return false
	}
	differ := 0
	for i := range own {
		if own[i] != other[i] {
			if !opposite(own[i], other[i]) {
				return false
			}
			differ++
		}
	}
	return differ == 1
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
func reversible(params [2]string, declared bool) bool {
	first, second := words(params[0]), words(params[1])
	only := func(own, other []string) []string {
		return slices.DeleteFunc(slices.Clone(own), func(w string) bool { return slices.Contains(other, w) })
	}
	x, y := only(first, second), only(second, first)
	// Two of a kind: `y.sameAs(y, x)` turns the question of `x.sameAs(x, y)` around.
	short := func(w string) bool { return len(w) <= 2 && w != "id" || w == "other" }
	if declared && (qualified(first, second) || qualified(second, first)) || sameKind(first, second) {
		return true
	}
	if len(x)+len(y) == 0 || slices.ContainsFunc(x, short) || slices.ContainsFunc(y, short) {
		return true
	}
	return slices.ContainsFunc(x, func(v string) bool {
		return slices.ContainsFunc(y, func(w string) bool { return opposite(v, w) })
	})
}

// qualified: displayName is a name as well, and groupTile a tile. Whoever hands one on in place of the other may well
// mean it. A userID is no id, though.
func qualified(short, long []string) bool {
	n := len(long) - len(short)
	return n > 0 && short[len(short)-1] != "id" && slices.Equal(short, long[n:])
}

// sameKind: ownerUserId and contactUserId are two of a kind, and what holds for one side is often written down for the
// other side too.
func sameKind(first, second []string) bool {
	n, m := len(first), len(second)
	return n > 2 && m > 2 && slices.Equal(first[n-2:], second[m-2:])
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
