package rules

import (
	"fmt"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// contextUses collects what the code does with one key: where it puts a value into a context, and where
// it asks for one.
type contextUses struct {
	of, named program.ID
	// set and read have the first place in production code, tests whether tests do it.
	set, read           string
	testsSet, testsRead bool
	// isFunc: the code asks for a function.
	isFunc bool
}

// place is a line of a file.
type place struct {
	file string
	line int32
}

// oneSidedContextKey reports values that the code asks a context for and never puts there, and values
// that it puts there and never asks for.
func oneSidedContextKey(c *context) []*diag.Finding {
	all, order := map[string]*contextUses{}, []*contextUses(nil)
	known := map[place]bool{}
	unclear := map[program.ID]bool{} // types with a key that is computed
	for _, pkg := range c.Sorted() {
		for _, k := range pkg.ContextKeys {
			of := pkg.ID(k.Type)
			known[place{pkg.Files[k.Pos.File].Path, k.Pos.Line}] = true
			if k.ID == "" {
				unclear[of] = true
				continue
			}
			u := all[k.ID]
			if u == nil {
				u = &contextUses{of: of, named: program.None}
				all[k.ID], order = u, append(order, u)
			}
			if k.Named != facts.None && u.named == program.None {
				u.named = pkg.ID(k.Named)
			}
			u.note(pkg, k)
		}
	}
	var out []*diag.Finding
	for _, u := range order {
		of := c.Symbols[u.of]
		if unclear[u.of] || (u.set == "") == (u.read == "") || !of.Handwritten() || c.IsPublic(of) || c.elsewhere(of, known) {
			continue
		}
		s := of
		if u.named != program.None {
			if s = c.Symbols[u.named]; !s.Handwritten() || c.IsPublic(s) || c.elsewhere(s, known) {
				continue
			}
		}
		if s.Decl.Planned || s.Decl.Unused || s.Decl.Kept || u.set != "" && u.testsRead || u.testsSet && u.isFunc { // the tests have their reasons
			continue
		}
		name := "`" + c.Display(s.ID) + "`"
		f := &diag.Finding{Key: s.Name, At: c.At(s.ID), LegitIf: "the code for the other side is about to come"}
		if u.read != "" {
			f.Message = fmt.Sprintf("code asks a context for %s, but nothing ever puts it there", name)
			f.Evidence = []string{"asked for at " + u.read, "the answer is always nil"}
			f.Fix = fmt.Sprintf("put the value into the context with %s where it is known, or delete the code that asks for it", name)
			if u.testsSet {
				f.Evidence = append(f.Evidence, "only tests do")
			}
		} else {
			f.Message = fmt.Sprintf("code puts %s into a context, but nothing ever asks for it", name)
			f.Evidence = []string{"put there at " + u.set}
			f.Fix = fmt.Sprintf("read %s where the value matters, or do not put it there", name)
		}
		out = append(out, f)
	}
	return numbered(out)
}

func (u *contextUses) note(pkg *program.Package, k facts.ContextKey) {
	test := pkg.Files[k.Pos.File].Test || pkg.TestSupport
	u.isFunc = u.isFunc || k.Func
	switch at := posPlace(pkg, k.Pos); {
	case test && k.Set:
		u.testsSet = true
	case test:
		u.testsRead = true
	case k.Set && u.set == "":
		u.set = at
	case !k.Set && u.read == "":
		u.read = at
	}
}

// elsewhere tells whether production code does something else with a key or its type than to put a value
// into a context or to ask for one, so that nobody knows what comes of it.
func (c *context) elsewhere(s *program.Symbol, known map[place]bool) bool {
	if c.UsedUnseen(s) {
		return true
	}
	for _, i := range s.In {
		r := &c.Refs[i]
		if r.Test || r.Access == facts.Assertion || known[place{r.Pkg.Files[r.File].Path, r.Line}] {
			continue
		}
		if r.From == program.None {
			return true
		}
		from := c.Symbols[r.From]
		if from.Parent == s.ID || from.Decl != nil && (from.Decl.Kind == facts.Const || from.Decl.Kind == facts.Var && from.Parent == program.None) {
			continue // a method of the type, or the declaration of a key
		}
		return true
	}
	return false
}
