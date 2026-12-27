package rules

import (
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// answersTwice reports HTTP handlers that answer with a failure in a branch and go on to the next
// answer.
func answersTwice(c *context) []*diag.Finding {
	m := &c.models.HTTP
	all := slices.Concat(m.Errors, m.Answers)
	ends, answers := c.reaching(m.Errors, 3), c.reaching(all, 3)
	var out []*diag.Finding
	for _, pkg := range c.Sorted() {
		for i := range pkg.Answers {
			a := &pkg.Answers[i]
			if a.Explained || !maintained(pkg, a.Pos.File) {
				continue
			}
			first := models.Match(m.Errors, a.First.Name) || a.Failure && a.First.Name != "(net/http.ResponseWriter).WriteHeader" && models.Match(m.Answers, a.First.Name)
			if id := pkg.ID(a.First.Func); id != program.None {
				if proc, ok := c.graph().ByFunc[id]; ok && c.graph().Procs[proc].Endless {
					continue // it ends with a panic, as in `panic(http.ErrAbortHandler)`
				}
				first = answers[id] && (a.Failure || ends[id] && failing.MatchString(c.Symbols[id].Decl.Name))
			}
			second, next := models.Match(all, a.Second.Name), a.Second.Name
			if id := pkg.ID(a.Second.Func); id != program.None {
				second, next = answers[id], c.Display(id)
			}
			at := program.Place(pkg, a.Pos)
			if !first || !second || len(out) > 0 && out[len(out)-1].At == at {
				continue
			}
			where, code := holder(pkg, a.From), cutText(a.Code, 80)
			name := "`" + c.Short(where) + "`"
			out = append(out, &diag.Finding{
				Key: where + " " + a.Code, At: at,
				Message:  name + " goes on after it has answered with a failure",
				Evidence: []string{fmt.Sprintf("the branch ends with `%s` and does not return", code), fmt.Sprintf("`%s` answers the same request again after it", next)},
				Fix:      fmt.Sprintf("in %s, return after `%s`", name, code),
				LegitIf:  "both calls belong to one answer",
			})
		}
	}
	return numbered(out)
}

// failing finds the names of functions that answer with a failure.
var failing = regexp.MustCompile(`(?i)(err|fail|bad|abort|notfound|unauth|forbid|invalid|denied|reject|internal)`)

// reaching finds the functions of the project that call one of the named ones, at most so many
// calls away.
func (c *context) reaching(names []string, most int) map[program.ID]bool {
	out := map[program.ID]bool{}
	for id, called := range c.foreignCalls() {
		if slices.ContainsFunc(called, func(name string) bool { return models.Match(names, name) }) {
			out[id] = true
		}
	}
	for range most - 1 {
		for _, id := range slices.Collect(maps.Keys(out)) {
			for _, i := range c.Symbols[id].In {
				if r := &c.Refs[i]; r.Access == facts.Call && r.From != program.None {
					out[r.From] = true
				}
			}
		}
	}
	return out
}
