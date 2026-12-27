package rules

import (
	"fmt"
	"go/token"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// singleImplInterface reports interfaces that one type implements and no test replaces.
func singleImplInterface(c *context) []*diag.Finding {
	implementers := c.typesByMethod()
	embedders := c.embedders()
	foreign := map[program.ID]bool{}
	converted := map[[2]program.ID]string{} // how the type is written
	for _, pkg := range c.Sorted() {
		for _, v := range pkg.Conversions {
			if v.Interface == facts.None {
				continue
			}
			if v.Type == facts.None {
				foreign[pkg.ID(v.Interface)] = true
			} else if v.Direct {
				star := ""
				if v.Pointer {
					star = "*"
				}
				converted[[2]program.ID{pkg.ID(v.Type), pkg.ID(v.Interface)}] = star + c.Display(pkg.ID(v.Type))
			}
		}
	}
	listed := c.inLists()
	custom := c.families(implementers)
	inStructs := c.embeddedInStructs()
	var out []*diag.Finding
	for _, s := range c.Symbols {
		if s.Iface == nil || !s.Handwritten() || s.Decl.Planned || examples.MatchString(s.File.Path) || len(s.Iface.Methods) == 0 || isGeneric(s.Iface) ||
			c.IsPublic(s) || len(embedders[s.ID]) > 0 || foreign[s.ID] || c.isTested(s) || listed[s.Name] || inStructs[s.ID] || custom[lastWord(s)] || c.implementedElsewhere(s) {
			continue
		}
		impls := implementing(s, implementers)
		// A constrained file stands for others that this build leaves out.
		if len(impls) != 1 || impls[0].Test || impls[0].File.Generated || impls[0].File.Constrained || impls[0].Decl.Generic || strings.HasPrefix(impls[0].Decl.Type, "func(") || isMock(impls[0].Decl.Name) {
			continue
		}
		impl := impls[0]
		// An interface in another package than its implementation keeps the two apart.
		as := converted[[2]program.ID{impl.ID, s.ID}]
		if as == "" || impl.Pkg != s.Pkg || c.narrows(s, impl) || c.isKind(s, implementers) {
			continue
		}
		out = append(out, c.singleImpl(s, impl, as))
	}
	return out
}

// narrows tells whether the interface shows a small part of a large type that others can use in
// full, and so keeps them from the rest.
func (c *context) narrows(iface, impl *program.Symbol) bool {
	exported := 0
	for _, m := range impl.Type.Methods {
		if token.IsExported(m.Name) {
			exported++
		}
	}
	if len(iface.Iface.Methods) == 1 && !token.IsExported(iface.Decl.Name) && exported >= 3 {
		return true // what the user of the type needs of it, written beside the user
	}
	return c.Exported(impl) && exported >= 6*len(iface.Iface.Methods)
}

func lastWord(s *program.Symbol) string {
	all := words(s.Decl.Name)
	if len(all) == 0 {
		return ""
	}
	return all[len(all)-1]
}

// families finds the last words of names that five interfaces or more have, of which one has several
// implementations or a test double. That is how the project builds things, and one of them without it
// would be the odd one out.
func (c *context) families(implementers map[string][]*program.Symbol) map[string]bool {
	count, several := map[string]int{}, map[string]bool{}
	for _, s := range c.Symbols {
		if s.Iface == nil || !s.Handwritten() || len(s.Iface.Methods) == 0 || isGeneric(s.Iface) {
			continue
		}
		word := lastWord(s)
		count[word]++
		several[word] = several[word] || len(implementing(s, implementers)) > 1
	}
	maps.DeleteFunc(several, func(word string, yes bool) bool { return !yes || count[word] < 5 })
	return several
}

// embeddedInStructs finds interfaces that a struct embeds to have their methods.
func (c *context) embeddedInStructs() map[program.ID]bool {
	out := map[program.ID]bool{}
	for _, s := range c.Symbols {
		if s.Decl != nil && s.Decl.Kind == facts.Field && s.Decl.Embedded {
			for _, k := range s.Decl.Exposes {
				out[s.Pkg.ID(k)] = true
			}
		}
	}
	return out
}

// isKind tells whether the interface is one of many: it extends one that several types implement,
// as the kinds of an expression do, or stands in a file with five others that have more
// implementations. A type in its place would be the odd one out.
func (c *context) isKind(iface *program.Symbol, implementers map[string][]*program.Symbol) bool {
	several := func(s *program.Symbol, n int) bool {
		return s.Iface != nil && len(s.Iface.Methods) > 0 && len(implementing(s, implementers)) >= n
	}
	if slices.ContainsFunc(iface.Iface.Embeds, func(k facts.Key) bool {
		base := c.Symbols[iface.Pkg.ID(k)]
		return several(base, 3) || base.Decl != nil && c.IsPublic(base)
	}) {
		return true
	}
	siblings := 0
	for _, s := range c.Symbols {
		if s != iface && s.Iface != nil && s.File == iface.File && several(s, 2) {
			siblings++
		}
	}
	return siblings >= 5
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

var listElement = regexp.MustCompile(`(?:\]|\bchan )([\w./-]+)|map\[string\]func\([^()]*\)\(([\w./-]+)`)

// inLists finds interfaces that are the elements of a slice, a map or a channel, or what its functions make: a registry with room for
// more, even if it holds one kind at the moment.
func (c *context) inLists() map[string]bool {
	out := map[string]bool{}
	for _, s := range c.Symbols {
		if s.Decl == nil || !strings.Contains(s.Decl.Type, "]") && !strings.Contains(s.Decl.Type, "chan ") {
			continue
		}
		for _, m := range listElement.FindAllStringSubmatch(s.Decl.Type, -1) {
			out[m[1]+m[2]] = true
		}
	}
	return out
}

// implementedElsewhere: files outside the analysis, for another system or in a module of their
// own, name every method. An error has more behind it than its methods: a nil pointer in its
// place is not nil.
func (c *context) implementedElsewhere(s *program.Symbol) bool {
	missing := slices.ContainsFunc(s.Iface.Methods, func(m facts.Signature) bool { return !c.Names[m.Name] })
	return !missing || slices.ContainsFunc(s.Iface.Methods, func(m facts.Signature) bool { return m.Name == "Error" })
}

// isTested: code asks values whether they implement the interface, which a type cannot replace.
func (c *context) isTested(s *program.Symbol) bool {
	return slices.ContainsFunc(s.In, func(i int32) bool { return c.Refs[i].Access == facts.Tested })
}

// isGeneric: which types implement I[T] depends on T.
func isGeneric(i *facts.Interface) bool {
	return slices.ContainsFunc(i.Methods, func(m facts.Signature) bool { return strings.Contains(m.Type, "$") })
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

func (c *context) singleImpl(iface, impl *program.Symbol, as string) *diag.Finding {
	far := slices.ContainsFunc(iface.In, func(n int32) bool { return c.Refs[n].Pkg != impl.Pkg })
	i, t := "`"+c.Display(iface.ID)+"`", "`"+c.Display(impl.ID)+"`"
	fix := fmt.Sprintf("use `%s` where %s is used now, and delete the interface", as, i)
	if far && !c.Exported(impl) {
		fix = fmt.Sprintf("export %s, use it where %s is used now, and delete the interface", t, i)
	}
	return &diag.Finding{
		Key: iface.Name, At: c.At(iface.ID),
		Message: fmt.Sprintf("interface %s has one implementation and no test double", i),
		Evidence: []string{
			fmt.Sprintf("%s: %s is the only type that implements it, tests included", c.declPlace(impl.ID), t),
			"a change of " + diag.Counted(len(iface.Iface.Methods), "method") + " has to be made in both places",
		},
		Fix:     fix,
		LegitIf: "a second implementation or a test double is about to come",
	}
}
