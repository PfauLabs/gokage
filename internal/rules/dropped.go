package rules

import (
	"fmt"
	"path"
	"regexp"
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
	if len(chain) == 0 || keepsBooks(s.Symbols[id].Decl.Name) || marks.MatchString(d.Code) || s.logsItself(pkg, d) || s.harmless(d) || d.Leaving || d.Late || s.cleansUpIn(pkg, d) || removes.MatchString(d.Code) {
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

// keepsBooks: what the function writes is about the work, such as when it was done last. The work
// itself is safe without it.
func keepsBooks(name string) bool {
	return slices.ContainsFunc(words(name), func(w string) bool {
		return slices.Contains([]string{"activity", "audit", "cache", "event", "events", "hash", "history", "last", "log", "logs", "metric", "metrics", "progress", "seen", "stats", "telemetry", "touch", "usage"}, w)
	})
}

// marks finds `_ = store.Set(key, true)`: what is done is marked, and would only be done again.
var marks = regexp.MustCompile(`\.Set\w*\(.*,\s*"?true"?\)$`)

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

// changes tells whether a call whose error is dropped changes something that lasts, so that a text
// which says that it has worked may be wrong.
func (s *seriousCalls) changes(pkg *program.Package, d *facts.Drop) bool {
	if d.Explained || d.Leaving || s.harmless(d) || removes.MatchString(d.Code) || s.cannotFail(pkg, d) || s.logsItself(pkg, d) {
		return false
	}
	id := pkg.ID(d.Func)
	if id == program.None {
		return models.Match(s.models.Errors.Serious, d.Callee)
	}
	decl := s.Symbols[id].Decl
	if decl == nil || keepsBooks(decl.Name) || keepsBooks(path.Base(s.Symbols[id].Pkg.Path)) || slices.Contains([]string{"close", "stop", "quit", "shutdown", "cancel", "flush", "sync"}, leadingWord(decl.Name)) ||
		deletes(decl.Name) && !gone.MatchString(d.Announces) {
		return false
	}
	if decl.Kind == facts.InterfaceMethod {
		return saves(decl.Name) || deletes(decl.Name)
	}
	chain := s.chain(id)
	return len(chain) > 0 && !runsCommand(chain)
}

// checkedNearby: the same function looks at the error of another such call, which the text is about. This
// one keeps books on the side.
func (s *seriousCalls) checkedNearby(pkg *program.Package, d *facts.Drop) bool {
	h, from := s.handled[pkg.ID(d.Func)], pkg.ID(d.From)
	return h != nil && from != program.None && h.callers[from] > 0
}

func deletes(name string) bool {
	return slices.Contains([]string{"delete", "remove", "revoke"}, leadingWord(name))
}

// gone finds texts that may speak of something that has been deleted.
var gone = regexp.MustCompile(`(?i)delet|remov|revok|clear|reset|unlink|success|\bok\b|\bdone\b`)

func (c *context) announced(pkg *program.Package, d *facts.Drop) *diag.Finding {
	f := c.dropped(pkg, d)
	callee := d.Callee
	if id := pkg.ID(d.Func); id != program.None {
		callee = c.Display(id)
	}
	f.Message = fmt.Sprintf("the code says %q whether `%s` has worked or not", cutText(d.Announces, 60), callee)
	at := program.Place(pkg, d.AnnouncedAt)
	f.Evidence = append(f.Evidence, fmt.Sprintf("line %d reports success, and nobody has looked at the error", at.Line))
	f.Fix = fmt.Sprintf("look at the error of `%s` first, and report the failure instead", callee)
	f.LegitIf = "the text is about something else"
	return f
}
