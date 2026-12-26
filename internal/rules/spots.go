package rules

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// spot is a place with the package it is in.
type spot struct {
	*facts.Spot
	pkg *program.Package
}

// spots lists the places of a kind, those in tests as well if asked.
func (c *context) spots(kind facts.SpotKind, tests bool) (out []spot) {
	for _, pkg := range c.Sorted() {
		for i := range pkg.Spots {
			if p := &pkg.Spots[i]; p.Kind == kind && (tests || !p.Explained && !pkg.TestSupport && maintained(pkg, p.Pos.File)) {
				out = append(out, spot{p, pkg})
			}
		}
	}
	return out
}

func (c *context) where(p spot) string {
	if id := p.pkg.ID(p.From); id != program.None {
		return "`" + c.Display(id) + "`"
	}
	return p.pkg.Files[p.Pos.File].Path
}

// called names the function that a place calls.
func (c *context) called(p spot) string {
	if p.Func != facts.None {
		return "`" + c.Display(p.pkg.ID(p.Func)) + "`"
	}
	return "`" + p.Callee + "`"
}

// unknownContextKey reports values that the code takes out of a context under a key that nothing
// in the project puts in.
func unknownContextKey(c *context) []*diag.Finding {
	m := &c.models.Context
	set, open := map[string]bool{}, map[string]bool{}
	var gets []spot
	for _, p := range c.spots(facts.ContextKey, true) {
		isSetter, isGetter := models.Match(m.Setters, p.Callee), models.Match(m.Getters, p.Callee)
		if isSetter && isGetter {
			isSetter, isGetter = p.Args > 1, p.Args == 1
		}
		switch {
		case isSetter && p.Open:
			open[p.Name] = true
		case isSetter:
			set[p.Name] = true
		case isGetter && !p.Open && !p.Explained && !p.pkg.Files[p.Pos.File].Test && !p.pkg.TestSupport && maintained(p.pkg, p.Pos.File):
			gets = append(gets, p)
		}
	}
	named := map[string]bool{}
	for _, pkg := range c.Sorted() {
		for _, m := range pkg.Mentions {
			named[m.Name] = true
		}
	}
	var out []*diag.Finding
	for _, p := range gets {
		typ, _, _ := strings.Cut(p.Name, "=")
		typ, _, _ = strings.Cut(typ, "@")
		_, own := c.ByName[strings.TrimPrefix(typ, "*")]
		if set[p.Name] || open[typ] || !own && (typ != "string" || len(set) == 0) {
			continue
		}
		key := strings.TrimPrefix(p.Name, "string=")
		if !own && named[strings.Trim(key, `"`)] {
			continue // a library may get the name of the key
		}
		out = append(out, &diag.Finding{
			Key: fmt.Sprintf("%s %s", holder(p.pkg, p.From), p.Name), At: program.Place(p.pkg, p.Pos),
			Message:  fmt.Sprintf("%s asks a context for %s, and nothing puts it in", c.where(p), "`"+c.Short(key)+"`"),
			Evidence: []string{fmt.Sprintf("`%s` always gives nil: no code of the project sets a value under this key, tests included", cutText(p.Code, 80))},
			Fix:      "set the value under the same key where the request comes in, or delete the code that asks for it",
			LegitIf:  "a library puts the value in",
		})
	}
	return numbered(out)
}

var failing = regexp.MustCompile(`(?i)(err|fail|bad|abort|notfound|unauth|forbid|invalid|denied|reject|internal)`)

// answersTwice reports handlers that answer with a failure in a branch and go on to the next answer.
func answersTwice(c *context) []*diag.Finding {
	m := &c.models.HTTP
	ends, answers := c.reaching(m.Errors, 3), c.reaching(slices.Concat(m.Errors, m.Answers), 3)
	var out []*diag.Finding
	for _, p := range c.spots(facts.AnswersOn, false) {
		first := models.Match(m.Errors, p.Callee) || p.Name != "" && models.Match(m.Answers, p.Callee) && !strings.HasSuffix(p.Callee, ".WriteHeader") && !strings.HasSuffix(p.Callee, ").Status")
		if id := p.pkg.ID(p.Func); id != program.None {
			first = answers[id] && (p.Name != "" || ends[id] && failing.MatchString(c.Symbols[id].Decl.Name))
		}
		second := models.Match(m.Errors, p.Value) || models.Match(m.Answers, p.Value)
		if p.Next != 0 {
			second = answers[p.pkg.ID(p.Next-1)]
		}
		at := program.Place(p.pkg, p.Pos)
		if !first || !second || len(out) > 0 && out[len(out)-1].At == at {
			continue
		}
		next := "`" + p.Value + "`"
		if p.Next != 0 {
			next = "`" + c.Display(p.pkg.ID(p.Next-1)) + "`"
		}
		out = append(out, &diag.Finding{
			Key: fmt.Sprintf("%s %s", holder(p.pkg, p.From), p.Code), At: at,
			Message:  fmt.Sprintf("%s goes on after it has answered with a failure", c.where(p)),
			Evidence: []string{fmt.Sprintf("the branch ends with `%s` and does not return", cutText(p.Code, 80)), fmt.Sprintf("%s answers the same request again after it", next)},
			Fix:      fmt.Sprintf("in %s, return after `%s`", c.where(p), cutText(p.Code, 80)),
			LegitIf:  "both parts belong to one answer",
		})
	}
	return numbered(out)
}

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
		found := slices.Collect(maps.Keys(out))
		for _, id := range found {
			for _, i := range c.Symbols[id].In {
				if r := &c.Refs[i]; r.Access == facts.Call && r.From != program.None {
					out[r.From] = true
				}
			}
		}
	}
	return out
}
