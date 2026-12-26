package rules

import (
	"go/token"
	"slices"
	"strings"
	"unicode"

	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// liveness is the set of symbols that some code can reach.
type liveness struct {
	*context
	// tests count as code that uses something.
	tests bool
	live  []bool
	// escaped marks types whose values become interface values, directly or inside another
	// value. Code that the graph does not show can call their methods.
	escaped []bool
	// byName lists the methods that a library calls by their names on values of a type.
	byName map[program.ID][]string
	// interfaces holds the methods of each interface of the project, by the name of each.
	interfaces map[string][][]facts.Signature
	queue      []program.ID
}

// newLiveness knows what interfaces ask for and which types become interface values, in tests
// too if tests is set.
func (c *context) newLiveness(tests bool) *liveness {
	l := &liveness{context: c, tests: tests, escaped: make([]bool, len(c.Symbols)),
		byName: c.calledByName(), interfaces: map[string][][]facts.Signature{}}
	add := func(methods []facts.Signature) {
		for _, m := range methods {
			l.interfaces[m.Name] = append(l.interfaces[m.Name], methods)
		}
	}
	for _, s := range c.Symbols {
		if s.Iface != nil {
			add(s.Iface.Methods)
		}
	}
	for _, pkg := range c.Sorted() {
		for _, methods := range pkg.Asked {
			add(methods)
		}
	}
	l.findEscapes()
	return l
}

// askedMethods marks the methods that some interface asks for, by any type that has them. The
// type need not fit the interface as a whole: a rule that would have a signature changed keeps
// away from names that mean something.
func (c *context) askedMethods() []bool {
	l := c.withTests()
	asked := make([]bool, len(c.Symbols))
	for _, s := range c.Symbols {
		if s.Type == nil {
			continue
		}
		for _, m := range s.Type.Methods {
			if m.Decl != facts.None && (errorMethod(m) || l.calledIn(s.ID, m.Name) || slices.Contains(s.Type.Answers, m.Name) || l.escaped[s.ID] && l.named(m)) {
				asked[s.Pkg.ID(m.Decl)] = true
			}
		}
	}
	return asked
}

// reachable finds what production code uses.
func (c *context) reachable() []bool {
	l := *c.inProduction()
	l.context = c
	l.live = make([]bool, len(c.Symbols))
	l.addRoots()
	return l.spread()
}

// reachableByTests finds what production code or tests use.
func (c *context) reachableByTests() []bool {
	l := *c.withTests()
	l.context = c
	l.live = make([]bool, len(c.Symbols))
	l.addRoots()
	return l.spread()
}

// reachableToo adds to what production code uses what some more symbols use.
func (c *context) reachableToo(live []bool, extra []program.ID) []bool {
	l := *c.inProduction()
	l.context = c
	l.live = slices.Clone(live)
	for _, id := range extra {
		l.mark(id)
	}
	return l.spread()
}

func (l *liveness) spread() []bool {
	for len(l.queue) > 0 {
		id := l.queue[len(l.queue)-1]
		l.queue = l.queue[:len(l.queue)-1]
		l.follow(id)
	}
	return l.live
}

func (l *liveness) mark(id program.ID) {
	if id != program.None && !l.live[id] {
		l.live[id] = true
		l.queue = append(l.queue, id)
	}
}

func (l *liveness) addRoots() {
	for i := range l.Refs {
		r := &l.Refs[i]
		if (r.From == program.None || r.Runs) && l.counts(r) {
			l.mark(r.To)
		}
	}
	for _, s := range l.Symbols {
		if s.Decl == nil {
			continue
		}
		if s.Test {
			if l.tests {
				l.mark(s.ID)
			}
			continue
		}
		isMain := s.Decl.Kind == facts.Func && s.Decl.Name == "main" && s.Pkg.Name == "main"
		if isMain || s.Decl.Bound || s.File.Generated || l.IsPublic(s) || l.UsedUnseen(s) {
			l.mark(s.ID)
		}
	}
}

// counts tells whether a reference is a use. A type that only `x.(T)` and `case T:` name has
// no values that could be found there.
func (l *liveness) counts(r *program.Ref) bool {
	if r.Access == facts.Assertion || r.Test && !l.tests {
		return false
	}
	return r.Access != facts.Tested || l.Symbols[r.To].Type == nil // an interface or an alias
}

func (l *liveness) follow(id program.ID) {
	s := l.Symbols[id]
	for _, i := range s.Out {
		if r := &l.Refs[i]; l.counts(r) {
			l.mark(r.To)
		}
	}
	if s.Type != nil {
		for _, m := range s.Type.Methods {
			if m.Decl != facts.None && l.callable(s, m) {
				l.mark(s.Pkg.ID(m.Decl))
			}
		}
	}
}

// callable tells whether code can call the method without naming it. That takes an interface
// that asks for it and that the type fits.
func (l *liveness) callable(s *program.Symbol, m facts.Signature) bool {
	if errorMethod(m) || l.calledIn(s.ID, m.Name) || slices.Contains(s.Type.Answers, m.Name) {
		return true
	}
	if !l.escaped[s.ID] && !l.IsPublic(s) { // other modules may put a public type into the interface
		return false
	}
	if slices.ContainsFunc(l.interfaces[m.Name], func(methods []facts.Signature) bool {
		return slices.ContainsFunc(methods, func(want facts.Signature) bool { return asksFor(want, m) }) &&
			!slices.ContainsFunc(methods, func(want facts.Signature) bool {
				return !slices.ContainsFunc(s.Type.Methods, func(own facts.Signature) bool { return asksFor(want, own) })
			})
	}) {
		return true
	}
	return slices.ContainsFunc(l.Foreign[shapeOf(m)], func(methods []facts.MethodShape) bool {
		return !slices.ContainsFunc(methods, func(want facts.MethodShape) bool {
			return !slices.ContainsFunc(s.Type.Methods, func(own facts.Signature) bool { return shapeOf(own) == want })
		})
	})
}

// named tells whether any interface has such a method.
func (l *liveness) named(m facts.Signature) bool {
	return l.Foreign[shapeOf(m)] != nil || slices.ContainsFunc(l.interfaces[m.Name], func(methods []facts.Signature) bool {
		return slices.ContainsFunc(methods, func(want facts.Signature) bool { return asksFor(want, m) })
	})
}

// asksFor compares a method of an interface with one of a type. Where a type parameter is
// involved, the numbers of parameters and results have to do.
func asksFor(want, own facts.Signature) bool {
	return want.Name == own.Name && (want.Type == own.Type ||
		shapeOf(want) == shapeOf(own) && (strings.Contains(want.Type, "$") || strings.Contains(own.Type, "$")))
}

func shapeOf(m facts.Signature) facts.MethodShape {
	return facts.MethodShape{Name: m.Name, Params: m.Params, Results: m.Results}
}

// errorMethod: without the first the type is no error, and package errors calls the others
// through interface literals.
func errorMethod(m facts.Signature) bool {
	switch m.Name {
	case "Error":
		return m.Type == "func()(string,)"
	case "Is":
		return m.Type == "func(error,)(bool,)"
	case "As":
		return m.Type == "func(any,)(bool,)"
	case "Unwrap":
		return m.Type == "func()(error,)" || m.Type == "func()([]error,)"
	}
	return false
}

// calledIn tells whether a library calls a method of the type by its name.
func (l *liveness) calledIn(id program.ID, method string) bool {
	return token.IsExported(method) && models.Match(l.byName[id], method)
}

// calledByName finds the types whose values go to a library that calls their methods by name, as kong
// does with the commands of a program, and which methods these are.
func (c *context) calledByName() map[program.ID][]string {
	out := map[program.ID][]string{}
	for _, caller := range c.models.Values.Callers {
		if !slices.ContainsFunc(c.Packages, func(pkg *facts.Package) bool {
			return slices.ContainsFunc(pkg.Foreign, func(name string) bool { return models.Match(caller.Functions, name) })
		}) {
			continue
		}
		for _, pkg := range c.Sorted() {
			for _, v := range pkg.Conversions {
				into := c.receivers(pkg, v)
				if v.Into == "" && v.Taker == facts.None { // in a list or a struct, on its way to a call beside it
					into = c.foreignCalls()[pkg.ID(v.From)]
				}
				if slices.ContainsFunc(into, func(name string) bool { return models.Match(caller.Functions, name) }) {
					for id := range c.holds(pkg.ID(v.Type)) {
						out[id] = append(out[id], caller.Methods...)
					}
				}
			}
		}
	}
	return out
}

// findEscapes marks converted types and everything a converted value holds: encoding/json,
// for one, looks for methods on the fields of what it gets.
func (l *liveness) findEscapes() {
	var stack []program.ID
	mark := func(id program.ID) {
		if id != program.None && !l.escaped[id] {
			l.escaped[id] = true
			stack = append(stack, id)
		}
	}
	for _, pkg := range l.Sorted() {
		for _, c := range pkg.Conversions {
			test := pkg.TestSupport || c.File >= 0 && pkg.Files[c.File].Test
			if !test || l.tests {
				mark(pkg.ID(c.Type))
			}
		}
	}
	for len(stack) > 0 {
		s := l.Symbols[stack[len(stack)-1]]
		stack = stack[:len(stack)-1]
		if s.Type != nil {
			for _, k := range s.Type.Reach {
				mark(s.Pkg.ID(k))
			}
		}
	}
}

// isMock tells whether a type stands in for another in tests, wherever it is declared.
func isMock(name string) bool {
	return strings.Contains(strings.ToLower(name), "noop") || slices.ContainsFunc(words(name), func(w string) bool {
		return strings.HasPrefix(w, "mock") || strings.HasPrefix(w, "fake") ||
			w == "stub" || w == "stubs" || w == "dummy" || w == "spy"
	})
}

// words splits `newHTTPTest_util` into new, http, test and util.
func words(name string) []string {
	var out []string
	start := 0
	runes := []rune(name)
	add := func(end int) {
		if end > start {
			out = append(out, strings.ToLower(string(runes[start:end])))
		}
	}
	for i, r := range runes {
		switch {
		case !unicode.IsLetter(r):
			add(i)
			start = i + 1
		case unicode.IsUpper(r) && i > 0 && (unicode.IsLower(runes[i-1]) || i+1 < len(runes) && unicode.IsLower(runes[i+1])):
			add(i)
			start = i
		}
	}
	add(len(runes))
	return out
}

// endsSomething tells whether a name says that the function shuts something down. Cancel and
// release have to be the whole matter: CancelOrder and ReleaseNotes are ordinary work.
func endsSomething(name string) bool {
	all := words(name)
	for i, w := range all {
		pair := w
		if i+1 < len(all) {
			pair += all[i+1] // CleanUp, ShutDown
		}
		switch {
		case slices.Contains([]string{"close", "stop", "shutdown", "cleanup", "teardown", "dispose", "flush"}, w),
			slices.Contains([]string{"cleanup", "shutdown", "teardown"}, pair):
			return true
		case i == 0 && slices.Contains([]string{"cancel", "release", "destroy", "kill", "reset", "clean"}, w):
			if len(all) == 1 || slices.Contains([]string{"all", "now", "lock", "locks", "resources"}, all[1]) {
				return true
			}
		}
	}
	return false
}
