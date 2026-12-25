package rules

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// silentError reports errors that production code drops without a word.
func silentError(c *context) []*diag.Finding {
	serious, custom := c.serious(), c.customDrops()
	var out []*diag.Finding
	for _, pkg := range c.Sorted() {
		if pkg.TestSupport {
			continue
		}
		seen, habit := map[string]int{}, habits(pkg)
		for i := range pkg.Drops {
			d := &pkg.Drops[i]
			own := pkg.ID(d.Func) != program.None && (d.Kind == facts.Blank || d.Kind == facts.Unchecked)
			// A function that returns no error has nowhere to send this one.
			if pkg.Files[d.Pos.File].Copied || !d.CanReturn && d.Kind != facts.Skipped && !own ||
				habit[[2]string{pkg.Files[d.Pos.File].Path, d.Callee}] {
				continue
			}
			why, ok := serious.matters(pkg, d)
			if own {
				why, ok = serious.ownMatters(pkg, d)
			}
			if !ok || d.Kind == facts.Partial && custom[d.Callee] || d.Explained || d.Checked || c.cannotFail(pkg, d) {
				continue
			}
			f := c.dropped(pkg, d, seen)
			f.Evidence = append(f.Evidence, why...)
			out = append(out, f)
		}
	}
	return out
}

// customDrops names the functions whose error the project leaves out in three places or more
// while it uses the value. That is a decision, whether good or not.
func (c *context) customDrops() map[string]bool {
	count := map[string]int{}
	for _, pkg := range c.Sorted() {
		for i := range pkg.Drops {
			if d := &pkg.Drops[i]; d.Kind == facts.Partial && d.NilUsed != "" && !d.Checked {
				count[d.Callee]++
			}
		}
	}
	out := map[string]bool{}
	for callee, n := range count {
		out[callee] = n >= 3
	}
	return out
}

// seriousCalls knows which functions of the project end in one whose failure matters.
type seriousCalls struct {
	*context
	// next is the callee on the shortest way there; a function that calls one itself has its
	// name in foreign.
	next    map[program.ID]program.ID
	foreign map[program.ID]string
	// handled says what other calls do with the error of a function.
	handled map[program.ID]*handling
}

func (c *context) serious() *seriousCalls {
	s := &seriousCalls{context: c, next: map[program.ID]program.ID{}, foreign: map[program.ID]string{}, handled: c.handlings()}
	var queue []program.ID
	for _, own := range c.Symbols {
		if own.Body != nil && models.Match(c.models.Errors.Serious, own.Name) {
			s.foreign[own.ID] = own.Name // named by the project
			queue = append(queue, own.ID)
		}
	}
	for _, pkg := range c.Sorted() {
		for _, call := range pkg.Calls {
			from, name := pkg.ID(call.From), pkg.Foreign[call.Callee]
			if from != program.None && s.foreign[from] == "" && models.Match(c.models.Errors.Serious, name) {
				s.foreign[from] = name
				queue = append(queue, from)
			}
		}
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, i := range c.Symbols[id].In {
			r := &c.Refs[i]
			if r.Access != facts.Call || r.From == program.None || s.foreign[r.From] != "" {
				continue
			}
			if _, known := s.next[r.From]; !known && r.From != id {
				s.next[r.From] = id
				queue = append(queue, r.From)
			}
		}
	}
	return s
}

// matters tells whether the loss of the error leads to a wrong result or to lost data. Code that
// is leaving with another error only cleans up.
func (s *seriousCalls) matters(pkg *program.Package, d *facts.Drop) (why []string, ok bool) {
	direct := models.Match(s.models.Errors.Serious, d.Callee)
	if !direct && s.harmless(d) {
		return nil, false
	}
	switch d.Kind {
	case facts.Blank, facts.Unchecked:
		return nil, direct && !d.Leaving && !s.cleansUpIn(pkg, d) && !removes.MatchString(d.Code) && !(d.Shown && models.Match(s.models.Errors.Prepares, d.Callee))
	case facts.Partial:
		return nil, (d.Func != facts.None || !d.Fixed) && s.givesNil(pkg, d)
	case facts.Ignored:
		if models.Match(s.models.Errors.Single, d.Callee) {
			return []string{"it also fails when there is no row, and the code does not ask which failure it is"}, d.Zero && !d.Hands && d.Tells
		}
		return nil, !d.Hands && (d.Claims && d.Func != facts.None || !d.Answers && !d.Shown && d.Tells && (direct || s.decodes(pkg, d)))
	case facts.PassedOver:
		return nil, models.Match(s.models.Errors.Rows, d.Callee)
	case facts.Spawned:
		return nil, false
	default:
		return nil, true
	}
}

// ownMatters does the same for `f()` and `_ = f()` of the project. Most such functions write to a
// cache or tell somebody something, so the project itself has to show that this error matters.
func (s *seriousCalls) ownMatters(pkg *program.Package, d *facts.Drop) (why []string, ok bool) {
	id, from := pkg.ID(d.Func), pkg.ID(d.From)
	chain := s.chain(id)
	if len(chain) == 0 || s.harmless(d) || d.Leaving || s.cleansUpIn(pkg, d) || removes.MatchString(d.Code) {
		return nil, false
	}
	if len(chain) > 1 {
		why = append(why, "it can fail for a reason: "+strings.Join(chain, " -> "))
	}
	if s.foreign[id] == s.Symbols[id].Name { // the project calls it serious
		return why, d.CanReturn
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

func leadingWord(name string) string {
	if all := words(name); len(all) > 0 {
		return all[0]
	}
	return ""
}

// removes finds the constant argument of a command that ends or removes something, such as
// "kill-session". It may be gone already.
var removes = regexp.MustCompile(`"-*(kill|stop|remove|rm|delete|abort|prune|clean|unset)\b[^"]*"`)

// cleansUpIn: the function that drops the error is there to end something.
func (s *seriousCalls) cleansUpIn(pkg *program.Package, d *facts.Drop) bool {
	id := pkg.ID(d.From)
	return id != program.None && endsSomething(s.Symbols[id].Decl.Name)
}

// decodes tells whether the call reads data that somebody else has written.
func (s *seriousCalls) decodes(pkg *program.Package, d *facts.Drop) bool {
	if id := pkg.ID(d.Func); id != program.None {
		return slices.Contains([]string{"decode", "unmarshal", "deserialize"}, leadingWord(s.Symbols[id].Decl.Name))
	}
	return models.Match(s.models.Errors.Decoders, d.Callee)
}

// chain gives the calls from a function of the project to the one that matters, nil if there is
// none. Longer chains prove little: most of a program writes something in the end.
func (s *seriousCalls) chain(id program.ID) []string {
	const longest = 4
	var out []string
	for len(out) < longest {
		out = append(out, "`"+s.Display(id)+"`")
		if name := s.foreign[id]; name == s.Symbols[id].Name {
			return out
		} else if name != "" {
			return append(out, "`"+name+"`")
		}
		next, ok := s.next[id]
		if !ok {
			return nil
		}
		id = next
	}
	return nil
}

// givesNil tells whether the code goes on to use a nil. A function of the project has to
// return one with an error; libraries are taken to keep that custom.
func (c *context) givesNil(pkg *program.Package, d *facts.Drop) bool {
	if d.NilUsed == "" {
		return false
	}
	id := pkg.ID(d.Func)
	if id == program.None {
		return d.Callee != "" && !ofModule(d.Callee)
	}
	return c.Symbols[id].Body != nil && slices.Contains(c.Symbols[id].Body.NilResults, d.NilAt)
}

// ofModule tells whether a method belongs to a type outside the standard library.
func ofModule(name string) bool {
	first, _, _ := strings.Cut(strings.TrimLeft(name, "(*"), "/")
	return strings.Contains(first, ".") && strings.Contains(name, "/")
}

// harmless looks a call up in the models. A pattern for any type, such as "*.Close", is about
// libraries: what a method of the project does can be read.
func (c *context) harmless(d *facts.Drop) bool {
	return slices.ContainsFunc(c.models.Errors.Harmless, func(p string) bool {
		return (d.Func == facts.None || !strings.HasPrefix(p, "*.")) && models.Match([]string{p}, d.Callee)
	})
}

// cannotFail tells whether the error comes from a function of the project that always
// returns nil, or what other such functions return.
func (c *context) cannotFail(pkg *program.Package, d *facts.Drop) bool {
	id := pkg.ID(d.Func)
	if id == program.None {
		return false
	}
	proc, ok := c.graph().ByFunc[id]
	return ok && c.errors().neverFails(proc)
}

func (c *context) dropped(pkg *program.Package, d *facts.Drop, seen map[string]int) *diag.Finding {
	where := pkg.Files[d.Pos.File].Path
	holder := where
	if id := pkg.ID(d.From); id != program.None {
		holder, where = c.Symbols[id].Name, "`"+c.Display(id)+"`"
	}
	callee := d.Callee
	if id := pkg.ID(d.Func); id != program.None {
		callee = c.Display(id)
	}
	if callee == "" {
		callee = "the call"
	} else {
		callee = "`" + callee + "`"
	}
	// Two drops of one callee in one function are told apart by their order.
	key := fmt.Sprintf("%s: %s", holder, cutText(d.Callee, 200))
	seen[key]++
	if n := seen[key]; n > 1 {
		key = fmt.Sprintf("%s #%d", key, n)
	}
	f := &diag.Finding{Key: key, At: program.Place(pkg, d.Pos)}
	switch d.Kind {
	case facts.Ignored:
		f.Message = fmt.Sprintf("%s reports success when %s fails", where, callee)
		f.Evidence = []string{fmt.Sprintf("`%s` does not use the error", cutText(d.Code, 80))}
		f.Fix = fmt.Sprintf("in %s, return the error, or say in a comment why a failure of %s is fine", where, callee)
		if d.Claims {
			f.Message = fmt.Sprintf("%s says that something was not found, whatever the error of %s is", where, callee)
			f.Fix = fmt.Sprintf("in %s, put the error of %s into the text, or ask for the failure that the text is about", where, callee)
		}
	case facts.PassedOver:
		f.Message = fmt.Sprintf("%s goes on without the row that %s cannot read", where, callee)
		f.Evidence = []string{fmt.Sprintf("`%s` leaves the row out of the result, and nobody learns about it", cutText(d.Code, 80))}
		f.Fix = fmt.Sprintf("in %s, return the error of %s", where, callee)
		f.LegitIf = "a result without the row is good enough"
	case facts.Unasked:
		f.Message = fmt.Sprintf("%s never asks whether a failure has ended its loop", where)
		f.Evidence = []string{fmt.Sprintf("`%s` also stops when reading fails, and nothing calls `%s.Err()`", cutText(d.Code, 80), d.NilUsed)}
		f.Fix = fmt.Sprintf("in %s, return the error of `%s.Err()` after the loop", where, d.NilUsed)
		f.LegitIf = "a part of the input is good enough"
	case facts.Unflushed:
		f.Message = fmt.Sprintf("%s never asks whether `%s` could write everything", where, d.NilUsed)
		f.Evidence = []string{fmt.Sprintf("`%s` returns nothing, and nothing calls `%s.Error()`", cutText(d.Code, 80), d.NilUsed)}
		f.Fix = fmt.Sprintf("in %s, return the error of `%s.Error()` after `%s.Flush()`", where, d.NilUsed, d.NilUsed)
		f.LegitIf = "a part of the output is good enough"
	case facts.Unchecked:
		f.Message = fmt.Sprintf("%s does not look at the error of %s", where, callee)
		f.Evidence = []string{fmt.Sprintf("`%s` leaves the result of the call unused", cutText(d.Code, 80))}
		f.Fix = fmt.Sprintf("in %s, return or handle the error of %s, or say in a comment why it does not matter", where, callee)
	case facts.Skipped:
		f.Message = fmt.Sprintf("%s does nothing when %s fails", where, callee)
		f.Evidence = []string{fmt.Sprintf("`%s` has an empty body", cutText(d.Code, 80))}
		f.Fix = fmt.Sprintf("in %s, return or handle the error of %s, or say in a comment why it does not matter", where, callee)
	case facts.Partial:
		f.Message = fmt.Sprintf("%s uses the nil that %s gives when it fails", where, callee)
		f.Evidence = []string{fmt.Sprintf("`%s` assigns the error to `_`, and the code goes on to use `%s`", cutText(d.Code, 80), d.NilUsed)}
		f.Fix = fmt.Sprintf("in %s, return or handle the error of %s before `%s` is used", where, callee, d.NilUsed)
		f.LegitIf = "the call cannot fail here"
	default:
		f.Message = fmt.Sprintf("%s drops the error of %s", where, callee)
		f.Evidence = []string{fmt.Sprintf("`%s` assigns the error to `_`", cutText(d.Code, 80))}
		f.Fix = fmt.Sprintf("in %s, return or handle the error of %s, or say in a comment why it does not matter", where, callee)
	}
	if f.LegitIf == "" {
		f.LegitIf = "the error cannot happen or does not matter here"
	}
	return f
}

func cutText(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return strings.TrimSpace(string(runes[:n])) + "…"
}
