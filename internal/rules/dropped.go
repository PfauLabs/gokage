package rules

import (
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// visible looks at a call whose failure mostly shows up soon. It counts if the same function returns
// the error of another one.
func (s *seriousCalls) visible(pkg *program.Package, d *facts.Drop) bool {
	return (d.Kind == facts.Blank || d.Kind == facts.Unchecked) && d.Nearby && !d.Leaving && !d.Late && !d.Shown && models.Match(s.models.Errors.Visible, d.Callee) &&
		!s.cleansUpIn(pkg, d) && !removes.MatchString(d.Code)
}

// logsItself tells whether the function that is called logs its error, so that somebody hears of it.
func (c *context) logsItself(pkg *program.Package, d *facts.Drop) bool {
	e := c.errors()
	proc, ok := e.graph.ByFunc[pkg.ID(d.Func)]
	return ok && slices.ContainsFunc(e.failures[proc], func(f *facts.Failure) bool { return e.logger(proc, f) != nil })
}

// ownMatters asks whether the project itself shows that the error of one of its functions matters.
// Most such functions write to a cache or tell somebody something.
func (s *seriousCalls) ownMatters(pkg *program.Package, d *facts.Drop) (why []string, ok bool) {
	id, from := pkg.ID(d.Func), pkg.ID(d.From)
	chain := s.chain(id)
	if len(chain) == 0 || s.logsItself(pkg, d) || s.harmless(d) || d.Leaving || d.Late || s.cleansUpIn(pkg, d) || removes.MatchString(d.Code) {
		return nil, false
	}
	if len(chain) > 1 {
		why = append(why, "it can fail for a reason: "+strings.Join(chain, " -> "))
	}
	h := s.handled[id]
	switch {
	case runsCommand(chain) || from != program.None && isGetter(s.Symbols[from].Decl.Name):
		return nil, false
	case h.callers[from] > 0:
		return append(why, "the same function looks at the error of another such call"), true
	case h.expected() && (d.CanReturn || d.Kind == facts.Unchecked || saves(s.Symbols[id].Decl.Name)):
		return append(why, diag.Counted(h.handled, "other call")+" of it look at the error"), true
	}
	return nil, false
}

// runsCommand: a process is a pager, a browser or a helper more often than work that is lost.
func runsCommand(chain []string) bool { return strings.Contains(chain[len(chain)-1], "os/exec.") }

// isGetter: the function is there for what it returns, and saves something on the side.
func isGetter(name string) bool {
	return slices.Contains([]string{"get", "load", "read", "find", "list", "lookup"}, leadingWord(name))
}

// saves tells whether a name says that the function keeps something.
func saves(name string) bool {
	return slices.Contains([]string{"save", "store", "write", "update", "set", "put", "add", "append", "insert", "create", "persist", "record", "rename"}, leadingWord(name))
}
