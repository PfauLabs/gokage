package program

import (
	"slices"

	"github.com/PfauLabs/gokage/internal/facts"
)

// ProcID is a function or function literal of the project, an index into Graph.Procs.
type ProcID int32

// Proc is a node of the call graph.
type Proc struct {
	facts.Proc
	Pkg *Package
	// Symbol is the declared function the code is written in.
	Symbol ID
	Outer  ProcID
	Test   bool
	// Sites are the calls in the code, In the calls that can reach it.
	Sites []*Site
	In    []*Site
}

// Site is a call with what it may run.
type Site struct {
	*facts.Site
	Caller ProcID
	// Calls are the functions of the project that may run, Foreign the others.
	Calls   []ProcID
	Foreign []string
	// Exact: the call names its target. Otherwise it goes through an interface or a function
	// value, and Calls holds everything that the facts show can be there.
	Exact bool
	// Given are functions of the project that a library gets as arguments, as in
	// t.Run(name, check).
	Given []ProcID
}

// Graph is the call graph of the project.
type Graph struct {
	Procs []*Proc
	// ByFunc finds the code of a declared function.
	ByFunc map[ID]ProcID
}

// maxTargets bounds what a dynamic call may run. More says that nothing is known.
const maxTargets = 8

// Graph links the calls of all packages. Interface calls go to the types that are converted to
// some interface, function values to what flows into their place.
func (p *Program) Graph() *Graph {
	g := &Graph{ByFunc: map[ID]ProcID{}}
	base := map[*Package]ProcID{}
	for _, pkg := range p.Sorted() {
		base[pkg] = ProcID(len(g.Procs))
		for _, proc := range pkg.Procs {
			node := &Proc{Proc: proc, Pkg: pkg, Symbol: pkg.ID(proc.Func), Outer: -1,
				Test: pkg.TestSupport || proc.File >= 0 && pkg.Files[proc.File].Test}
			if proc.Outer >= 0 {
				node.Outer = base[pkg] + ProcID(proc.Outer)
			} else if node.Symbol != None {
				g.ByFunc[node.Symbol] = ProcID(len(g.Procs))
			}
			g.Procs = append(g.Procs, node)
		}
	}
	l := linker{Program: p, Graph: g, base: base, slots: map[string][]node{}, impls: p.implementations(), found: map[ID][]ID{}}
	for _, pkg := range p.Sorted() {
		for _, f := range pkg.Flows {
			name := pkg.Slots[f.Slot]
			l.slots[name] = append(l.slots[name], l.nodes(pkg, f.From)...)
		}
	}
	for _, pkg := range p.Sorted() {
		for i := range pkg.Sites {
			s := &pkg.Sites[i]
			site := &Site{Site: s, Caller: base[pkg] + ProcID(s.Proc)}
			l.resolve(site, pkg)
			g.Procs[site.Caller].Sites = append(g.Procs[site.Caller].Sites, site)
			for _, to := range site.Calls {
				g.Procs[to].In = append(g.Procs[to].In, site)
			}
		}
	}
	return g
}

// node is a target with the package that numbers it.
type node struct {
	pkg *Package
	t   facts.Target
}

type linker struct {
	*Program
	*Graph
	base  map[*Package]ProcID
	slots map[string][]node
	impls map[string][]implementation
	// found remembers the answers of implementers.
	found map[ID][]ID
}

// implementation is a method of a type that becomes an interface value.
type implementation struct{ typ, method ID }

func (l *linker) nodes(pkg *Package, ts []facts.Target) []node {
	out := make([]node, len(ts))
	for i, t := range ts {
		out[i] = node{pkg, t}
	}
	return out
}

// each visits the nodes, and in the place of a slot those that the code puts into it.
func (l *linker) each(stack []node, visit func(node)) {
	seen := map[string]bool{}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n.t.Slot == 0 {
			visit(n)
		} else if name := n.pkg.Slots[n.t.Slot-1]; !seen[name] {
			seen[name] = true
			stack = append(stack, l.slots[name]...)
		}
	}
}

// proc gives the code of a node that names a function or a literal.
func (l *linker) proc(n node) (ProcID, bool) {
	if n.t.Proc != 0 {
		return l.base[n.pkg] + ProcID(n.t.Proc-1), true
	}
	if n.t.Func == 0 {
		return 0, false
	}
	proc, ok := l.ByFunc[n.pkg.ID(n.t.Func-1)]
	return proc, ok
}

func (l *linker) resolve(site *Site, pkg *Package) {
	site.Exact = len(site.Targets) == 1 && site.Targets[0].Method == 0 && site.Targets[0].Slot == 0
	calls := map[ProcID]bool{}
	l.each(l.nodes(pkg, site.Targets), func(n node) {
		switch t := n.t; {
		case t.Foreign != 0:
			site.Foreign = append(site.Foreign, n.pkg.Foreign[t.Foreign-1])
		case t.Method != 0:
			method := n.pkg.ID(t.Method - 1)
			if _, ok := l.found[method]; !ok {
				l.found[method] = l.implementers(method)
			}
			for _, m := range l.found[method] {
				if proc, ok := l.ByFunc[m]; ok {
					calls[proc] = true
				}
			}
		default:
			if proc, ok := l.proc(n); ok {
				calls[proc] = true
			}
		}
	})
	if len(site.Foreign) > 0 {
		site.Given = l.given(pkg, site.Args)
	}
	if !site.Exact && len(calls)+len(site.Foreign) > maxTargets {
		site.Foreign = nil
		return
	}
	for proc := range calls {
		site.Calls = append(site.Calls, proc)
	}
	slices.Sort(site.Calls)
}

// given finds the functions among the arguments of a call, also those that come through a parameter.
func (l *linker) given(pkg *Package, args []facts.Argument) (out []ProcID) {
	var targets []node
	for _, arg := range args {
		targets = append(targets, l.nodes(pkg, arg.Targets)...)
	}
	l.each(targets, func(n node) {
		if proc, ok := l.proc(n); ok {
			out = append(out, proc)
		}
	})
	slices.Sort(out)
	return slices.Compact(out)
}

// implementations lists the methods of types that become interface values, by name and type.
func (p *Program) implementations() map[string][]implementation {
	converted := map[ID]bool{}
	for _, pkg := range p.ByPath {
		for _, c := range pkg.Conversions {
			if c.Direct && c.Type != facts.None {
				converted[pkg.ID(c.Type)] = true
			}
		}
	}
	out := map[string][]implementation{}
	for _, s := range p.Symbols {
		if s.Type == nil || !converted[s.ID] || s.Test {
			continue
		}
		for _, m := range s.Type.Methods {
			if m.Decl != facts.None {
				out[m.Name+m.Type] = append(out[m.Name+m.Type], implementation{s.ID, s.Pkg.ID(m.Decl)})
			}
		}
	}
	return out
}

// implementers finds the methods that a call of an interface method may run: those of types
// that have all methods of the interface.
func (l *linker) implementers(method ID) []ID {
	m := l.Symbols[method]
	if m.Parent == None || l.Symbols[m.Parent].Iface == nil {
		return nil
	}
	methods := l.Symbols[m.Parent].Iface.Methods
	i := slices.IndexFunc(methods, func(s facts.Signature) bool { return s.Name == m.Decl.Name })
	if i < 0 {
		return nil
	}
	var out []ID
	for _, found := range l.impls[methods[i].Name+methods[i].Type] {
		has := l.Symbols[found.typ].Type.Methods
		if !slices.ContainsFunc(methods, func(want facts.Signature) bool {
			return !slices.ContainsFunc(has, func(m facts.Signature) bool { return m.Name == want.Name && m.Type == want.Type })
		}) {
			out = append(out, found.method)
		}
	}
	return out
}

// ProcName names a function for people; a literal goes by the function around it.
func (p *Program) ProcName(g *Graph, id ProcID) string {
	proc := g.Procs[id]
	if proc.Symbol == None {
		return "an initializer of " + p.PackageName(proc.Pkg.Path)
	}
	name := "`" + p.Display(proc.Symbol) + "`"
	if proc.Outer >= 0 {
		return "a function literal in " + name
	}
	return name
}
