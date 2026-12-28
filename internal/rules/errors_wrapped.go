package rules

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// typeAssertion is what the facts call `err.(T)` and the cases of a type switch.
const typeAssertion = "a type assertion"

// looksOutside tells whether a question sees only the outermost error and not what it wraps.
func looksOutside(by string) bool {
	return by == "==" || by == typeAssertion || strings.HasPrefix(by, "os.")
}

// neverMatchingError reports questions for an error that always get the same answer: no.
func neverMatchingError(c *context) []*diag.Finding {
	e := c.errors()
	return numbered(append(e.askedOutside(), e.neverMade()...))
}

// askedOutside finds questions such as `err == ErrX` and os.IsNotExist(err) for an error that
// arrives only inside of another one, so that the answer is always no.
func (e *errorFlow) askedOutside() []*diag.Finding {
	var out []*diag.Finding
	for i := range e.graph.Procs {
		proc := program.ProcID(i)
		if !e.maintained(proc) {
			continue
		}
		for _, ask := range e.asks[proc] {
			if !looksOutside(ask.By) || ask.Deeper || slices.ContainsFunc(e.asks[proc], func(other *facts.ErrorAsk) bool { return e.asksAgain(ask, other) }) {
				continue
			}
			for _, target := range ask.For {
				name := e.same(target.Name)
				if from, ok := e.onlyWrapped(proc, ask, name); ok {
					out = append(out, e.outsideFinding(proc, ask, name, from))
				}
			}
		}
	}
	return out
}

// asksAgain: `err != ErrX && errors.Cause(err) != ErrX` looks at what is wrapped as well.
func (e *errorFlow) asksAgain(ask, other *facts.ErrorAsk) bool {
	return other != ask && other.Pos.File == ask.Pos.File && other.Pos.Line == ask.Pos.Line &&
		slices.ContainsFunc(ask.For, func(x facts.Origin) bool {
			return slices.ContainsFunc(other.For, func(y facts.Origin) bool { return e.same(x.Name) == e.same(y.Name) })
		})
}

// onlyWrapped gives a place that the error with the name comes from, if it is wrapped on every
// way to the question and all ways are known.
func (e *errorFlow) onlyWrapped(proc program.ProcID, ask *facts.ErrorAsk, name string) (from step, ok bool) {
	known := true
	e.trace(proc, ask.Of, func(s step) bool {
		switch {
		case !known:
			return false
		case strings.HasPrefix(ask.By, "os.") && !s.wrapped && slices.ContainsFunc(e.names(s), isSystemError):
			known = false // os.IsNotExist looks into these itself
		case slices.Contains(e.names(s), name):
			if s.lost == nil && !e.takenOut(s, name) && !slices.Contains(ask.Not, name) {
				if known = s.wrapped; known && !ok {
					from, ok = s, true
				}
			}
		case s.wrapped || s.lost != nil:
		case s.Kind == facts.Unknown, s.Kind == facts.Given && e.fromOutside(s), s.Kind == facts.Returned && e.mayGiveAnything(s):
			known = false
		}
		return true
	})
	return from, ok && known
}

// isSystemError: the types of package os that hold what the system has said.
func isSystemError(name string) bool {
	return slices.Contains([]string{"io/fs.PathError", "os.LinkError", "os.SyscallError"}, strings.TrimLeft(name, "*"))
}

// fromOutside: nothing in the project calls the function, so that nobody knows what it gets.
func (e *errorFlow) fromOutside(s step) bool {
	return s.proc < 0 || s.at == nil && len(e.graph.Procs[s.proc].In) == 0
}

// mayGiveAnything tells whether a call may return errors that the trace does not see.
func (e *errorFlow) mayGiveAnything(s step) bool {
	site := e.site(s.pkg, s.Index)
	if !site.Exact || s.at != nil && s.at.depth >= deepestTrace {
		return true
	}
	return slices.ContainsFunc(site.Foreign, func(name string) bool {
		return !models.Match(e.models.Errors.Wrappers, name)
	})
}

func (e *errorFlow) outsideFinding(proc program.ProcID, ask *facts.ErrorAsk, name string, from step) *diag.Finding {
	key, asker := e.holder(proc)
	quoted := strings.Join(e.quotedErrors([]string{name}), "")
	by, instead := "`"+ask.By+"`", fmt.Sprintf("`errors.Is(err, %s)`", path.Base(name))
	if ask.By == typeAssertion {
		by, instead = ask.By, "`errors.As`"
	}
	return &diag.Finding{
		Key:      fmt.Sprintf("outside %s: %s", key, name),
		At:       program.Place(e.graph.Procs[proc].Pkg, ask.Pos),
		Message:  fmt.Sprintf("%s asks for %s with %s, which never finds it", asker, quoted, by),
		Evidence: []string{fmt.Sprintf("%s can come from %s, and is wrapped on every way from there", quoted, e.madeBy(from)), fmt.Sprintf("%s does not look at what an error wraps", by)},
		Fix:      fmt.Sprintf("in %s, ask with %s", asker, instead),
		LegitIf:  "the code is not meant to see the wrapped error",
	}
}

// madeBy says where a step finds its error.
func (e *errorFlow) madeBy(s step) string {
	if s.Kind == facts.Returned {
		site := e.site(s.pkg, s.Index)
		return fmt.Sprintf("%s at %s", e.calleeName(site), e.sitePlace(site))
	}
	where := s.pkg.Name
	if s.proc >= 0 {
		where = e.ProcName(e.graph, s.proc)
	}
	return fmt.Sprintf("%s at %s:%d:%d", where, s.pkg.Files[s.File].Path, s.Line, s.Column)
}
