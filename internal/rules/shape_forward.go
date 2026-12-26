package rules

import (
	"fmt"
	"go/token"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// forwardingWrapper reports functions that pass their parameters on to another function, when
// not even their name says something that the other one does not. An exported wrapper is the
// face that a package shows to others, and one with a comment and several callers has a job.
func forwardingWrapper(c *context) []*diag.Finding {
	var out []*diag.Finding
	for _, s := range c.Symbols {
		if s.Forward == nil || s.Forward.Named || token.IsExported(s.Decl.Name) || !c.adjustable(s) || production(c.calls()[s.ID]) == 0 ||
			s.Body != nil && s.Body.Doc != "" && production(c.calls()[s.ID]) > 2 {
			continue
		}
		if s.Forward.Target == facts.None {
			// A wrapper around a library keeps the dependency in one place.
			if name := s.Forward.Callee; inStandardLibrary(name) && slices.Equal(words(s.Decl.Name), words(lastName(name))) {
				out = append(out, c.forwarding(s, nil))
			}
			continue
		}
		if t := c.Symbols[s.Pkg.ID(s.Forward.Target)]; c.sameMeaning(s, t) &&
			!t.File.Constrained && !c.Names[t.Decl.Name] { // else the name belongs to one version for each system
			out = append(out, c.forwarding(s, t))
		}
	}
	return out
}

// lastName is the bare name of a function such as "(*bytes.Buffer).Write".
func lastName(name string) string { return name[strings.LastIndexByte(name, '.')+1:] }

// inStandardLibrary: only import paths of other origin have a dot in their first part.
func inStandardLibrary(name string) bool {
	path := strings.TrimLeft(name, "(*")
	dir, _, nested := strings.Cut(path, "/")
	return !nested || !strings.Contains(dir, ".")
}

// sameMeaning tells whether the names consist of the same words, apart from the name of the
// package that the second is in: cleanPath and paths.Clean.
func (c *context) sameMeaning(s, t *program.Symbol) bool {
	if t.Decl == nil {
		return false
	}
	own, other := words(s.Decl.Name), words(t.Decl.Name)
	if t.Pkg != s.Pkg {
		pkg := words(t.Pkg.Name)
		own = slices.DeleteFunc(own, func(w string) bool {
			return (slices.Contains(pkg, w) || slices.Contains(pkg, w+"s")) && !slices.Contains(other, w)
		})
	}
	return slices.Equal(own, other)
}

// forwarding describes a wrapper around t, or around a function of the standard library if t
// is nil.
func (c *context) forwarding(s, t *program.Symbol) *diag.Finding {
	name, callee := "`"+c.Display(s.ID)+"`", "`"+s.Forward.Callee+"`"
	if t != nil {
		callee = "`" + c.Display(t.ID) + "`"
	}
	calls := c.calls()[s.ID]
	f := &diag.Finding{
		Key: s.Name, At: c.At(s.ID),
		Message:  fmt.Sprintf("%s does nothing but call %s", name, callee),
		Evidence: []string{diag.Counted(len(calls), "call") + ": " + whereCalled(calls)},
		Fix:      fmt.Sprintf("call %s instead of %s, and delete %s", callee, name, name),
		LegitIf:  fmt.Sprintf("%s is about to do more than %s, or the callers must not depend on it", name, callee),
	}
	if t != nil {
		f.Evidence = append([]string{c.declPlace(t.ID) + ": " + callee + " takes and returns the same"}, f.Evidence...)
	}
	return f
}
