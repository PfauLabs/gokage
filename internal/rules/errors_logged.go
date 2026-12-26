package rules

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"slices"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// logger gives the first call in the branch that logs the error.
func (e *errorFlow) logger(proc program.ProcID, fail *facts.Failure) *program.Site {
	for _, i := range fail.Calls {
		if site := e.site(e.graph.Procs[proc].Pkg, i); e.logs(site) {
			return site
		}
	}
	return nil
}

// nearby bounds the calls between two log lines. Who is further away knows less about the
// failure than the line that logs it first.
const nearby = 3

// toStderr: a command that prints an error talks to its user, a log line to somebody else.
func (e *errorFlow) toStderr(s *program.Site) bool {
	return slices.ContainsFunc(s.Foreign, func(name string) bool { return models.Match(e.models.Logging.Writers, name) })
}

// oneOfSeveral: a loop tries again after the error, so that the function logs each try and the
// outer line only that all have failed. An outer line in the loop itself logs each one again.
func oneOfSeveral(at *frame, log *program.Site) bool {
	for ; at != nil; at = at.outer {
		if at.site.TriesOn && (at.site.Caller != log.Caller || !log.Loop) {
			return true
		}
	}
	return false
}

// relogged is a function that logs errors and returns them, with the calls up the chain that
// log what it returned.
type relogged struct {
	proc  program.ProcID
	inner []*facts.Failure
	outer []*program.Site
}

// logAndReturn reports functions that log an error and return it, when a caller logs what it
// got again. One function is one finding.
func logAndReturn(c *context) []*diag.Finding {
	e := c.errors()
	found := map[program.ProcID]*relogged{}
	for i, p := range e.graph.Procs {
		if p.Test {
			continue
		}
		for _, site := range p.Sites {
			if !e.logs(site) && !e.logsAndExits(site) {
				continue
			}
			for _, arg := range e.args[site] {
				if arg.Known {
					continue // it logs one error out of many
				}
				e.trace(program.ProcID(i), arg.From, func(s step) bool {
					if s.at == nil || s.proc < 0 || s.at.depth > nearby || !s.at.sure() || !e.maintained(s.proc) || oneOfSeveral(s.at, site) {
						return true
					}
					for _, fail := range e.failures[s.proc] {
						if fail.Explained || fail.Without || !slices.ContainsFunc(fail.From, s.Same) {
							continue
						}
						if inner := e.logger(s.proc, fail); inner == nil || inner == site || e.toStderr(inner) != e.toStderr(site) {
							continue
						}
						at := found[s.proc]
						if at == nil {
							at = &relogged{proc: s.proc}
							found[s.proc] = at
						}
						if !slices.Contains(at.inner, fail) {
							at.inner = append(at.inner, fail)
						}
						if !slices.Contains(at.outer, site) {
							at.outer = append(at.outer, site)
						}
					}
					return true
				})
			}
		}
	}
	var out []*diag.Finding
	for _, proc := range slices.Sorted(maps.Keys(found)) {
		// An example shows how to use a library, whose own log most programs never turn on.
		if !slices.ContainsFunc(found[proc].outer, func(site *program.Site) bool {
			return !scriptDir.MatchString(path.Dir(e.sitePlace(site)))
		}) {
			continue
		}
		out = append(out, e.reloggedFinding(found[proc]))
	}
	return numbered(out)
}

func (e *errorFlow) reloggedFinding(at *relogged) *diag.Finding {
	slices.SortFunc(at.inner, func(a, b *facts.Failure) int { return cmp.Compare(a.Pos.Line, b.Pos.Line) })
	key, name := e.holder(at.proc)
	callee := e.source(at.proc, at.inner[0].From)
	caller := e.ProcName(e.graph, at.outer[0].Caller)
	var inner, outer []string
	for _, fail := range at.inner {
		site := e.logger(at.proc, fail)
		inner = append(inner, fmt.Sprintf("`%s` at %s logs it first", site.Foreign[0], e.sitePlace(site)))
	}
	for _, site := range at.outer {
		outer = append(outer, fmt.Sprintf("`%s` at %s logs what %s returned", site.Foreign[0], e.sitePlace(site), name))
	}
	return &diag.Finding{
		Key:      key,
		At:       program.Place(e.graph.Procs[at.proc].Pkg, at.inner[0].Pos),
		Message:  fmt.Sprintf("%s logs the error of %s and returns it, and %s logs it again", name, callee, caller),
		Evidence: append(some(inner, "such call"), some(outer, "such call")...),
		Fix:      fmt.Sprintf("in %s, return the error with what the log line says, using `fmt.Errorf` and `%%w`, and leave the logging to %s", name, caller),
		LegitIf:  "the two logs have different readers",
		Declared: e.declared(at.proc),
	}
}
