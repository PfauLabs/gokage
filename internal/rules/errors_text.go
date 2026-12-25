package rules

import (
	"fmt"
	"go/token"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// stringlyMatchedError reports functions that search the text of errors which the project
// makes itself with that text. One function is one finding.
func stringlyMatchedError(c *context) []*diag.Finding {
	e := c.errors()
	found := make([][]textMatch, len(e.graph.Procs))
	foreign := make([][]*facts.ErrorAsk, len(e.graph.Procs))
	received := map[string]bool{}
	for i := range e.graph.Procs {
		proc := program.ProcID(i)
		if e.graph.Procs[proc].Test {
			continue
		}
		for _, ask := range e.asks[proc] {
			if ask.Text == "" || label.MatchString(ask.Text) {
				continue
			}
			m := textMatch{ErrorAsk: ask}
			e.trace(proc, ask.Of, func(s step) bool {
				if s.Kind == facts.Received {
					received[strings.ToLower(ask.Text)] = true
				}
				if s.Kind == facts.Message && !e.inTest(s) && matches(ask, s.Text) && (ask.Const == "" || ask.Const != s.Const) && !e.answered(ask, s) &&
					!slices.ContainsFunc(m.made, func(o step) bool { return o.Same(s.Origin) && o.pkg == s.pkg }) {
					m.made = append(m.made, s)
				}
				return true
			})
			if len(m.made) == 0 && !ask.Explained {
				foreign[i] = append(foreign[i], ask)
			}
			if len(m.made) > 0 && !ask.Explained && e.maintained(proc) {
				found[i] = append(found[i], m)
			}
		}
	}
	var out []*diag.Finding
	for i, all := range found {
		// The text of a message that goes from one process to another is a part of the protocol.
		// A search for texts that nobody here writes is meant for another program, and one of ours
		// among them imitates it.
		all = slices.DeleteFunc(all, func(m textMatch) bool {
			return received[strings.ToLower(m.Text)] || slices.ContainsFunc(foreign[i], func(o *facts.ErrorAsk) bool {
				return slices.ContainsFunc(o.Of, func(of facts.Origin) bool { return slices.ContainsFunc(m.Of, of.Same) })
			})
		})
		if len(all) > 0 {
			out = append(out, e.stringlyFinding(program.ProcID(i), all))
		}
	}
	return numbered(out)
}

// answered: a question before the search has taken out the error with the text, by its variable
// or by one that it wraps.
func (e *errorFlow) answered(ask *facts.ErrorAsk, s step) bool {
	taken := func(name string) bool { return slices.Contains(ask.Not, name) || e.takenOut(s, e.same(name)) }
	if s.sentinel != "" && taken(s.sentinel) {
		return true
	}
	return s.proc >= 0 && slices.ContainsFunc(e.results[s.proc], func(r *facts.ErrorResult) bool {
		return slices.Contains(r.From, s.Origin) && slices.ContainsFunc(r.From, func(o facts.Origin) bool {
			return o.Kind == facts.Variable && o.Wrapped && o.File == s.File && o.Line == s.Line && taken(o.Name)
		})
	})
}

// label is a single word or a prefix such as "error: ". Too many errors have it.
var label = regexp.MustCompile(`^\w*:?\s*$`)

// textMatch is a search with the places that write the text.
type textMatch struct {
	*facts.ErrorAsk
	made []step
}

// inTest: errors in _test.go files are not in the facts, those in packages for tests are.
func (e *errorFlow) inTest(s step) bool { return s.File < 0 || s.pkg.TestSupport }

var formatVerb = regexp.MustCompile(`%%|%[-+# 0-9.\[\]*]*[a-zA-Z]`)

// fixedParts splits a format at its verbs.
func fixedParts(format string) []string {
	parts := []string{""}
	at := 0
	for _, m := range formatVerb.FindAllStringIndex(format, -1) {
		parts[len(parts)-1] += format[at:m[0]]
		if at = m[1]; format[m[0]:m[1]] == "%%" {
			parts[len(parts)-1] += "%"
		} else {
			parts = append(parts, "")
		}
	}
	parts[len(parts)-1] += format[at:]
	return parts
}

// matches tells whether an error made with the format has the text that the code looks for,
// whatever its arguments are.
func matches(ask *facts.ErrorAsk, format string) bool {
	if ask.Fold {
		format = strings.ToLower(format)
	}
	parts := fixedParts(format)
	if strings.Contains(ask.By, "regexp") {
		re, err := regexp.Compile(ask.Text)
		return err == nil && !re.MatchString("") && slices.ContainsFunc(parts, re.MatchString)
	}
	has := func(text string) bool {
		if ask.Fold {
			text = strings.ToLower(text)
		}
		if ask.By == "==" || ask.By == "strings.EqualFold" {
			return len(parts) == 1 && parts[0] == text
		}
		switch ask.By {
		case "strings.HasPrefix":
			return strings.HasPrefix(parts[0], text)
		case "strings.HasSuffix":
			return strings.HasSuffix(parts[len(parts)-1], text)
		}
		return slices.ContainsFunc(parts, func(part string) bool { return strings.Contains(part, text) })
	}
	return has(ask.Text) && !slices.ContainsFunc(ask.With, func(text string) bool { return !has(text) })
}

func (e *errorFlow) stringlyFinding(proc program.ProcID, found []textMatch) *diag.Finding {
	key, name := e.holder(proc)
	pkg := e.graph.Procs[proc].Pkg
	first := found[0].made[0]
	f := &diag.Finding{
		Key:      key,
		At:       program.Place(pkg, found[0].Pos),
		Message:  fmt.Sprintf("%s tells an error that %s makes by its text", name, e.maker(first)),
		LegitIf:  "the same text also comes from another program, and nothing else tells that error",
		Declared: e.declared(proc),
	}
	for _, m := range found {
		s := m.made[0]
		line := fmt.Sprintf("`%s` at %s looks for %q, which is written at %s:%d:%d", m.By, posPlace(pkg, m.Pos), cutText(m.Text, 60), s.pkg.Files[s.File].Path, s.Line, s.Column)
		if len(m.made) > 1 {
			line += " and at " + diag.Counted(len(m.made)-1, "other place")
		}
		f.Evidence = append(f.Evidence, line)
	}
	f.Evidence = some(f.Evidence, "text")
	f.Fix = e.askInstead(pkg, first)
	if first.lost != nil {
		f.Fix += fmt.Sprintf("; %s at %s has to become `%%w` for that", howLost(first.lost.Erasure), posPlace(first.lost.pkg, first.lost.Pos))
	}
	return f
}

// askInstead says how code of a package can ask for an error that has only a text so far, or
// a variable that the package may not see.
func (e *errorFlow) askInstead(from *program.Package, s step) string {
	near := from == s.pkg
	reachable := near || e.CanImport(from.Path, s.pkg.Path)
	home := "`" + e.PackageName(s.pkg.Path) + "`"
	if !reachable {
		home = fmt.Sprintf("a package that both `%s` and %s can import", e.PackageName(from.Path), home)
	}
	if s.sentinel == "" {
		variable := "ErrX"
		if near {
			variable = "errX"
		}
		return fmt.Sprintf("declare a variable for this error in %s, such as `var %s = errors.New(...)`, wrap it with `%%w` in %s, and ask for it with `errors.Is`",
			home, variable, e.maker(s))
	}
	name := s.sentinel[strings.LastIndexByte(s.sentinel, '.')+1:]
	switch {
	case near:
		return fmt.Sprintf("ask `errors.Is(err, %s)` instead", name)
	case !reachable:
		return fmt.Sprintf("move `%s` to %s, and ask for it with `errors.Is`", e.Short(s.sentinel), home)
	case !token.IsExported(name):
		return fmt.Sprintf("export `%s`, and ask for it with `errors.Is`", e.Short(s.sentinel))
	}
	return fmt.Sprintf("ask `errors.Is(err, %s.%s)` instead", s.pkg.Name, name)
}

// maker names the function or variable that holds the text.
func (e *errorFlow) maker(s step) string {
	if s.sentinel != "" {
		return "`" + e.Short(s.sentinel) + "`"
	}
	return e.ProcName(e.graph, s.proc)
}
