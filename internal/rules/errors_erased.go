package rules

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// erased is a place that turns an error into text though somebody asks for it later.
type erased struct {
	*loss
	// wanted maps the names of the errors that are asked for to the first place that does.
	wanted map[string]asked
}

// typeAssertion is what the facts call `err.(T)` and the cases of a type switch.
const typeAssertion = "a type assertion"

type asked struct {
	*facts.ErrorAsk
	proc program.ProcID
	// source says where the error comes from: a call, or a value of our own.
	source string
}

// errorSourceErasure starts at the places that ask for an error and follows the value they
// look at back to where such an error comes from. An erasure on the way makes the question
// pointless.
func errorSourceErasure(c *context) []*diag.Finding {
	e := c.errors()
	found := map[*facts.Erasure]*erased{}
	var order []*erased
	for i := range e.graph.Procs {
		proc := program.ProcID(i)
		if e.graph.Procs[proc].Test {
			continue
		}
		for _, ask := range e.asks[proc] {
			for _, target := range ask.For {
				name := e.same(target.Name)
				for _, s := range e.lostOnTheWay(proc, ask, name) {
					at := found[s.lost.Erasure]
					if at == nil {
						at = &erased{s.lost, map[string]asked{}}
						found[s.lost.Erasure] = at
						order = append(order, at)
					}
					if _, ok := at.wanted[name]; !ok {
						at.wanted[name] = asked{ask, proc, e.madeBy(s)}
					}
				}
			}
		}
	}
	var out []*diag.Finding
	for _, at := range order {
		out = append(out, e.erasedFinding(at))
	}
	return numbered(append(out, e.neverMade()...))
}

// lostOnTheWay finds the places that an error with the name comes from and never arrives,
// because one call on the way keeps only its text. An error that also arrives whole from the
// same place is left out: `the key is missing` and `something the key needs is missing` differ.
// The end of a context means the same everywhere. An error that is turned into text twice is
// left out too: it rarely matters to somebody that far away.
func (e *errorFlow) lostOnTheWay(proc program.ProcID, ask *facts.ErrorAsk, name string) []step {
	type place struct {
		pkg *program.Package
		facts.Origin
	}
	where := func(s step) place {
		o := s.Origin
		o.Wrapped, o.Erased = false, 0
		return place{s.pkg, o}
	}
	whole := map[place]bool{}
	var lost []step
	e.trace(proc, ask.Of, func(s step) bool {
		if slices.Contains(e.names(s), name) && !e.takenOut(s, name) {
			if s.lost == nil {
				whole[where(s)] = true
			} else if s.lost.outer == nil && !e.onPurpose(s.lost, name) {
				lost = append(lost, s)
			}
		}
		return true
	})
	return slices.DeleteFunc(lost, func(s step) bool { return whole[where(s)] && !strings.HasPrefix(name, "context.") })
}

// onPurpose tells whether the code has a reason to keep only the text.
func (e *errorFlow) onPurpose(l *loss, name string) bool {
	return l.proc < 0 || l.Chosen || l.Explained || !e.maintained(l.proc) || e.asksBefore(l, name)
}

// asksBefore tells whether the function that erases an error has asked for it itself, so that
// it is another error whose text it keeps.
func (e *errorFlow) asksBefore(l *loss, name string) bool {
	asksFor := func(asks []*facts.ErrorAsk, about func(facts.Origin) bool) bool {
		return slices.ContainsFunc(asks, func(a *facts.ErrorAsk) bool {
			return slices.ContainsFunc(a.Of, about) &&
				slices.ContainsFunc(a.For, func(o facts.Origin) bool { return e.same(o.Name) == name })
		})
	}
	if asksFor(e.asks[l.proc], l.of.Same) {
		return true
	}
	// Or through a function such as isNotFound(err).
	for _, site := range e.graph.Procs[l.proc].Sites {
		for _, arg := range e.args[site] {
			if !slices.ContainsFunc(arg.From, l.of.Same) {
				continue
			}
			for _, to := range site.Calls {
				if asksFor(e.asks[to], func(o facts.Origin) bool { return o.Kind == facts.Given && o.Index == arg.Index }) {
					return true
				}
			}
		}
	}
	return false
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

func (e *errorFlow) erasedFinding(at *erased) *diag.Finding {
	key, name := e.holder(at.proc)
	wanted := slices.Sorted(maps.Keys(at.wanted))
	errs := strings.Join(e.quotedErrors(wanted), " and ")
	first := at.wanted[wanted[0]]
	askPkg := e.graph.Procs[first.proc].Pkg
	f := &diag.Finding{
		Key:     fmt.Sprintf("%s: %s", key, strings.Join(wanted, ", ")),
		At:      program.Place(at.pkg, at.Pos),
		Message: fmt.Sprintf("%s keeps only the text of an error, and %s asks for %s later", name, e.ProcName(e.graph, first.proc), errs),
	}
	for _, w := range wanted {
		a := at.wanted[w]
		pkg := e.graph.Procs[a.proc].Pkg
		by := a.By
		if by != typeAssertion {
			by = "`" + by + "`"
		}
		f.Evidence = append(f.Evidence, fmt.Sprintf("`%s` can come from %s; %s asks for it with %s, which never finds it behind %s",
			e.Short(w), a.source, posPlace(pkg, a.Pos), by, howLost(at.How)))
	}
	switch call, verb, ok := strings.Cut(at.How, " with %"); {
	case ok:
		f.Fix = fmt.Sprintf("in %s, write `%%w` instead of `%%%s` for the error in `%s`", name, verb, call)
	default:
		f.Fix = fmt.Sprintf("in %s, return the error itself, or wrap it with `fmt.Errorf` and `%%w`", name)
	}
	if first.By == "==" || first.By == typeAssertion {
		f.Fix += fmt.Sprintf(", and ask with `errors.Is` or `errors.As` at %s", posPlace(askPkg, first.Pos))
	}
	f.LegitIf = fmt.Sprintf("callers of %s must not learn about %s", name, errs)
	return f
}
