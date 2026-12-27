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

// logsItself tells whether the function that is called logs its error, so that somebody hears of it.
func (c *context) logsItself(pkg *program.Package, d *facts.Drop) bool {
	e := c.errors()
	proc, ok := e.graph.ByFunc[pkg.ID(d.Func)]
	return ok && slices.ContainsFunc(e.failures[proc], func(f *facts.Failure) bool { return e.logger(proc, f) != nil })
}

// keepsBooks: what the function writes is about the work, such as when it was done last. The work
// itself is safe without it.
func keepsBooks(name string) bool {
	return slices.ContainsFunc(words(name), func(w string) bool {
		return slices.Contains([]string{"activity", "audit", "cache", "event", "events", "hash", "history", "last", "log", "logs", "metric", "metrics", "progress", "seen", "stats", "telemetry", "touch", "usage"}, w)
	})
}

// runsCommand: a process is a pager, a browser or a helper more often than work that is lost.
func runsCommand(chain []string) bool { return strings.Contains(chain[len(chain)-1], "os/exec.") }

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
	from := pkg.ID(d.From)
	return from != program.None && s.checked[pkg.ID(d.Func)][from]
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
