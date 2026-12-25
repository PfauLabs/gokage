package rules

import (
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// inconsistentError reports `f()` and `_ = f()` where other calls of f look at the error: those of
// the project for its own functions, and those beside it for a library function that writes.
func inconsistentError(c *context) []*diag.Finding {
	serious := c.serious()
	var out []*diag.Finding
	for _, pkg := range c.Sorted() {
		if pkg.TestSupport {
			continue
		}
		for i := range pkg.Drops {
			d := &pkg.Drops[i]
			if d.Kind != facts.Blank && d.Kind != facts.Unchecked || pkg.Files[d.Pos.File].Copied || d.Explained || serious.named(pkg, d) {
				continue
			}
			var why []string
			var ok bool
			if dropsOwn(pkg, d) {
				why, ok = serious.ownMatters(pkg, d)
				ok = ok && !c.cannotFail(pkg, d) && !c.logsItself(pkg, d)
			} else {
				why, ok = []string{"the same function returns the error of another such call"}, d.CanReturn && d.Nearby && !d.Leaving && !d.Late && !d.Shown &&
					models.Match(c.models.Errors.Visible, d.Callee) && !serious.cleansUpIn(pkg, d) && !removes.MatchString(d.Code)
			}
			if ok {
				f := c.dropped(pkg, d)
				f.Evidence = append(f.Evidence, why...)
				out = append(out, f)
			}
		}
	}
	return numbered(out)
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
	if len(chain) == 0 || s.harmless(d) || d.Leaving || d.Late || s.cleansUpIn(pkg, d) || removes.MatchString(d.Code) {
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
