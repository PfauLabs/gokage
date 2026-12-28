package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// unusedInterfaceMethod reports methods that nobody calls through their interface. Every
// implementation and every test double has to have them for nothing.
func unusedInterfaceMethod(c *context) []*diag.Finding {
	declared := map[string]int{} // how many interfaces have a method, by its name and type
	for _, s := range c.Symbols {
		if s.Decl != nil && s.Decl.Kind == facts.InterfaceMethod {
			declared[s.Decl.Name+s.Decl.Type]++
		}
	}
	needed := c.neededMethods(declared)
	embedders, implementers, promoted := c.embedders(), c.typesByMethod(), c.promoted()
	var out []*diag.Finding
	for _, s := range c.Symbols {
		if s.Iface == nil || s.Iface.Constraint || !s.Handwritten() || s.File.Constrained || !c.live()[s.ID] || c.IsPublic(s) || promoted[s.ID] ||
			c.asksForType(s, embedders) || len(s.Children) < 2 {
			continue
		}
		impls := implementing(s, implementers)
		var unused []program.ID
		for _, id := range s.Children {
			m := c.Symbols[id]
			if !m.Decl.Unused && !needed[id] && !c.Names[m.Decl.Name] && !c.libraryAsks(m) && !c.calledThrough(m, impls, declared) {
				unused = append(unused, id)
			}
		}
		if len(unused) == 0 || len(unused) == len(s.Children) {
			continue // values of an interface without calls go somewhere that the graph does not show
		}
		unused = slices.DeleteFunc(unused, func(id program.ID) bool { return c.isMarker(id, impls) || c.sharedByEmbedding(id, impls) })
		if len(unused) > 0 {
			out = append(out, c.unusedMethods(s, unused, impls))
		}
	}
	return out
}

// calledThrough tells whether code uses the method through the interface. A wrapper whose
// method of the same name only passes the call on needs it because the interface has it, unless
// somebody calls the wrapper itself, by its type or through a second interface.
func (c *context) calledThrough(m *program.Symbol, impls []*program.Symbol, declared map[string]int) bool {
	alone := declared[m.Decl.Name+m.Decl.Type] == 1
	passesOn := func(id program.ID) bool {
		return alone && id != program.None && c.Symbols[id].Decl.Name == m.Decl.Name &&
			slices.ContainsFunc(impls, func(t *program.Symbol) bool { return t.ID == c.Symbols[id].Parent })
	}
	used := func(s *program.Symbol, except func(program.ID) bool) bool {
		return slices.ContainsFunc(s.In, func(i int32) bool {
			r := &c.Refs[i]
			return r.Access != facts.Assertion && !except(r.From)
		})
	}
	return used(m, func(from program.ID) bool { return passesOn(from) && !used(c.Symbols[from], passesOn) })
}

// libraryAsks: an interface that repeats a method of a library or of errors says what it takes
// to be one of its types.
func (c *context) libraryAsks(m *program.Symbol) bool {
	i := slices.IndexFunc(c.Symbols[m.Parent].Iface.Methods, func(s facts.Signature) bool { return s.Name == m.Decl.Name })
	if i < 0 {
		return false
	}
	s := c.Symbols[m.Parent].Iface.Methods[i]
	return errorMethod(s) || c.Foreign[shapeOf(s)] != nil
}

// embedders maps an interface to those that embed it.
func (c *context) embedders() map[program.ID][]program.ID {
	out := map[program.ID][]program.ID{}
	for _, s := range c.Symbols {
		if s.Iface != nil {
			for _, k := range s.Iface.Embeds {
				id := s.Pkg.ID(k)
				out[id] = append(out[id], s.ID)
			}
		}
	}
	return out
}

// asksForType: code asks values whether they implement the interface or one that embeds it, so
// each method may be there to tell types apart.
func (c *context) asksForType(s *program.Symbol, embedders map[program.ID][]program.ID) bool {
	seen := map[program.ID]bool{}
	for stack := []program.ID{s.ID}; len(stack) > 0; {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[id] {
			continue
		}
		seen[id] = true
		if c.isTested(c.Symbols[id]) {
			return true
		}
		stack = append(stack, embedders[id]...)
	}
	return false
}

// neededMethods marks the interface methods that must stay for a value of the interface to fit
// into another one, by assignment or because a struct embeds it.
func (c *context) neededMethods(declared map[string]int) map[program.ID]bool {
	out := map[program.ID]bool{}
	for _, pkg := range c.Sorted() {
		for _, n := range pkg.Narrowings {
			from := c.Symbols[pkg.ID(n.Iface)]
			if from.Iface == nil {
				continue
			}
			for _, m := range from.Iface.Methods {
				own := from.Pkg.ID(m.Decl)
				if slices.ContainsFunc(n.Methods, func(want facts.Signature) bool {
					return want.Name == m.Name && (want.Decl == facts.None || pkg.ID(want.Decl) != own)
				}) {
					out[own] = true
				}
			}
		}
	}
	l := c.withTests()
	for _, s := range c.Symbols {
		if s.Type == nil {
			continue
		}
		for _, m := range s.Type.Methods {
			if m.Decl == facts.None {
				continue
			}
			id := s.Pkg.ID(m.Decl)
			if d := c.Symbols[id].Decl; d != nil && d.Kind == facts.InterfaceMethod &&
				(declared[m.Name+m.Type] > 1 || errorMethod(m) || l.escaped[s.ID] && l.Foreign[shapeOf(m)] != nil) {
				out[id] = true
			}
		}
	}
	return out
}

// declared lists the declarations that give types a method of their interface. Types that embed
// one type share its method.
func (c *context) declared(method program.ID, impls []*program.Symbol) []*program.Symbol {
	var out []*program.Symbol
	for _, t := range impls {
		for _, m := range t.Type.Methods {
			if m.Name != c.Symbols[method].Decl.Name || m.Decl == facts.None {
				continue
			}
			if impl := c.Symbols[t.Pkg.ID(m.Decl)]; impl.Decl != nil && impl.Decl.Kind == facts.Method && !slices.Contains(out, impl) {
				out = append(out, impl)
			}
		}
	}
	return out
}

// isMarker: a method without code exists to say that a type belongs to the interface. So does
// one that says true for most types.
func (c *context) isMarker(method program.ID, impls []*program.Symbol) bool {
	own := c.declared(method, impls)
	empty, constant := 0, 0
	for _, impl := range own {
		switch {
		case impl.Body == nil:
		case impl.Body.Size == 0:
			empty++
		case impl.Body.OneLine && impl.Body.Size == 2: // the return and one name
			constant++
		}
	}
	return empty == len(own) || strings.HasSuffix(c.Symbols[method].Decl.Type, ")(bool,)") && 2*constant > len(own)
}

// sharedByEmbedding: several types have the method from the one that declares it and calls it,
// so the interface costs nobody anything.
func (c *context) sharedByEmbedding(method program.ID, impls []*program.Symbol) bool {
	own := c.declared(method, impls)
	return len(own) == 1 && len(impls) > 1 && c.isCalled(own[0])
}

func (c *context) isCalled(s *program.Symbol) bool {
	return slices.ContainsFunc(s.In, func(i int32) bool { return c.Refs[i].Access == facts.Call })
}

// promoted marks the interfaces that a struct of the public API embeds: their methods are
// methods of the struct.
func (c *context) promoted() map[program.ID]bool {
	out := map[program.ID]bool{}
	for _, s := range c.Symbols {
		if s.Decl != nil && s.Decl.Embedded && s.Parent != program.None && c.IsPublic(c.Symbols[s.Parent]) {
			for _, k := range s.Decl.Exposes {
				out[s.Pkg.ID(k)] = true
			}
		}
	}
	return out
}

func (c *context) unusedMethods(s *program.Symbol, unused []program.ID, impls []*program.Symbol) *diag.Finding {
	name := "`" + c.Display(s.ID) + "`"
	bare := make([]string, len(unused))
	methods := make([]string, len(unused))
	for i, id := range unused {
		bare[i] = c.Symbols[id].Decl.Name
		methods[i] = "`" + bare[i] + "`"
	}
	var types, called []program.ID
	for _, id := range unused {
		for _, impl := range c.declared(id, impls) {
			if !slices.Contains(types, impl.Parent) {
				types = append(types, impl.Parent)
			}
			if c.isCalled(impl) {
				called = append(called, impl.ID)
			}
		}
	}
	these, them := "this one", "it"
	if len(unused) > 1 {
		these, them = "these", "them"
	}
	calls := "and no code calls " + these + " on a value of it, tests included"
	if slices.ContainsFunc(unused, func(id program.ID) bool { return len(c.Symbols[id].In) > 0 }) {
		calls += "; methods of the same name that pass a call on do not count"
	}
	f := &diag.Finding{
		Key: s.Name + " " + strings.Join(bare, ","), At: c.At(unused[0]),
		Message:  fmt.Sprintf("nobody calls %s through the interface %s", listed(methods), name),
		Evidence: []string{fmt.Sprintf("the interface has %s, %s", diag.Counted(len(s.Iface.Methods), "method"), calls)},
		Fix:      fmt.Sprintf("delete %s from %s, and from the types where nothing else uses %s", listed(methods), name, them),
		LegitIf:  fmt.Sprintf("a caller of %s is about to come", listed(methods)),
	}
	if len(types) > 0 {
		f.Evidence = append(f.Evidence, "types that have to implement "+them+": "+listed(c.quoted(types)))
	}
	if len(called) > 0 {
		f.Evidence = append(f.Evidence, "code calls "+listed(c.quoted(called))+" without the interface, so that stays")
	}
	return f
}

// typesByMethod finds the types that have a method, by its name and type.
func (c *context) typesByMethod() map[string][]*program.Symbol {
	out := map[string][]*program.Symbol{}
	for _, s := range c.Symbols {
		if s.Type != nil {
			for _, m := range s.Type.Methods {
				out[m.Name+m.Type] = append(out[m.Name+m.Type], s)
			}
		}
	}
	return out
}

// isTested: code asks values whether they implement the interface, which a type cannot replace.
func (c *context) isTested(s *program.Symbol) bool {
	return slices.ContainsFunc(s.In, func(i int32) bool { return c.Refs[i].Access == facts.Tested })
}

// implementing finds the types that have every method of the interface.
func implementing(iface *program.Symbol, byMethod map[string][]*program.Symbol) []*program.Symbol {
	methods := iface.Iface.Methods
	impls := slices.Clone(byMethod[methods[0].Name+methods[0].Type])
	for _, m := range methods[1:] {
		have := byMethod[m.Name+m.Type]
		impls = slices.DeleteFunc(impls, func(s *program.Symbol) bool { return !slices.Contains(have, s) })
	}
	return impls
}
