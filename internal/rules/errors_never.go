package rules

import (
	"fmt"
	"slices"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// plainSentinel: the variable holds nothing but a text. One that wraps another error can be
// found through that.
func (e *errorFlow) plainSentinel(s *program.Symbol) bool {
	v, ok := e.sentinels[s.Name]
	return ok && len(v.From) == 1 && v.From[0].Kind == facts.Message
}

// namedTwice: a question over several lines names the variable more than once, so that a function
// literal in it may return it.
func (e *errorFlow) namedTwice(s *program.Symbol, proc program.ProcID, at facts.Pos) bool {
	times := 0
	for _, i := range s.In {
		if r := &e.Refs[i]; r.Pkg == e.graph.Procs[proc].Pkg && r.File == at.File && at.Line <= r.Line && r.Line <= at.EndLine {
			times++
		}
	}
	return at.Line < at.EndLine && times > 1
}

// neverMade finds questions for an error variable of the project that nothing returns. All
// that names the variable are the questions, so the answer is always no.
func (e *errorFlow) neverMade() []*diag.Finding {
	type question struct {
		*facts.ErrorAsk
		proc program.ProcID
	}
	questions := map[string][]question{}
	for i, p := range e.graph.Procs {
		// An Is method answers for the variable: errors that have it are found with it.
		if p.Test || p.Symbol != program.None && e.Symbols[p.Symbol].Decl.Name == "Is" {
			continue
		}
		for _, a := range e.asks[program.ProcID(i)] {
			for _, o := range a.For {
				if o.Kind == facts.Variable {
					questions[o.Name] = append(questions[o.Name], question{a, program.ProcID(i)})
				}
			}
		}
	}
	var out []*diag.Finding
	for _, s := range e.Symbols {
		all := questions[s.Name]
		if len(all) == 0 || !s.Handwritten() || e.IsPublic(s) || e.Names[s.Decl.Name] || s.File.Constrained || !e.plainSentinel(s) || !e.maintained(all[0].proc) {
			continue
		}
		// Any other use may return it, such as the function literal in `walk(..., func() error { return
		// errFound }) == errFound`, and a test that names it shows what an implementation elsewhere
		// can return.
		if slices.ContainsFunc(all, func(q question) bool { return e.namedTwice(s, q.proc, q.Pos) }) || slices.ContainsFunc(s.In, func(i int32) bool {
			r := &e.Refs[i]
			return r.Test || !slices.ContainsFunc(all, func(q question) bool {
				return e.graph.Procs[q.proc].Pkg == r.Pkg && q.Pos.File == r.File && q.Pos.Line <= r.Line && r.Line <= q.Pos.EndLine
			})
		}) {
			continue
		}
		asker, name := e.ProcName(e.graph, all[0].proc), "`"+e.Display(s.ID)+"`"
		f := &diag.Finding{
			Key:      "never " + s.Name,
			At:       program.Place(e.graph.Procs[all[0].proc].Pkg, all[0].Pos),
			Message:  fmt.Sprintf("%s asks for %s, and nothing returns it", asker, name),
			Evidence: []string{fmt.Sprintf("%s:%d: %s is declared, and only questions name it", s.File.Path, s.Decl.Pos.Line, name)},
			Fix:      fmt.Sprintf("return %s where that failure happens, wrapped with `%%w` if there is more to say; or delete it and the code in %s that waits for it", name, asker),
			LegitIf:  "code that this build leaves out returns it",
			Declared: []diag.Location{e.At(s.ID)},
		}
		for _, q := range all[1:] {
			f.Evidence = append(f.Evidence, fmt.Sprintf("%s asks for it too, at %s", e.ProcName(e.graph, q.proc), posPlace(e.graph.Procs[q.proc].Pkg, q.Pos)))
		}
		f.Evidence = some(f.Evidence, "question")
		out = append(out, f)
	}
	return out
}
