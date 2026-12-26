package rules

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/internal/rule"
	"github.com/PfauLabs/gokage/models"
)

// silentError reports errors that production code loses where the code does not show it.
func silentError(c *context) []*diag.Finding { return c.lost()[rule.SilentError] }

// droppedError reports errors that the code drops for everybody to see, where that may matter.
func droppedError(c *context) []*diag.Finding { return c.lost()[rule.DroppedError] }

// falseSuccess reports code that drops the error of a write and then says that it has worked.
func falseSuccess(c *context) []*diag.Finding { return c.lost()[rule.FalseSuccess] }

func lostErrors(c *context) map[*rule.Rule][]*diag.Finding {
	serious, custom := c.serious(), c.customDrops()
	out := map[*rule.Rule][]*diag.Finding{}
	for _, pkg := range c.Sorted() {
		if pkg.TestSupport {
			continue
		}
		habit := habits(pkg)
		for i := range pkg.Drops {
			d := &pkg.Drops[i]
			if pkg.Files[d.Pos.File].Copied {
				continue
			}
			var r *rule.Rule
			var why []string
			if d.Restores || habit[[2]string{pkg.Files[d.Pos.File].Path, d.Callee}] < habitual {
				r, why = serious.judge(pkg, d, custom)
			}
			if r != rule.SilentError && d.Announces != "" && serious.changes(pkg, d) {
				out[rule.FalseSuccess] = append(out[rule.FalseSuccess], c.announced(pkg, d))
			} else if r != nil {
				f := c.dropped(pkg, d)
				f.Evidence = append(f.Evidence, why...)
				out[r] = append(out[r], f)
			}
		}
	}
	for r, found := range out {
		out[r] = numbered(found)
	}
	return out
}

// judge tells which rule reports a lost error, nil if none does, and why the error matters.
func (s *seriousCalls) judge(pkg *program.Package, d *facts.Drop, custom map[string]int) (r *rule.Rule, why []string) {
	own := dropsOwn(pkg, d) && !s.named(pkg, d)
	if !own && !d.CanReturn && !s.anywhere(d) {
		return nil, nil
	}
	why, ok := s.matters(pkg, d)
	if own {
		why, ok = s.ownMatters(pkg, d)
	}
	soon := !own && !ok && s.visible(pkg, d)
	if soon {
		why, ok = []string{besides}, true
	}
	if !ok || d.Kind == facts.Partial && custom[d.Callee] >= habitual || d.Explained || d.Checked || s.cannotFail(pkg, d) {
		return nil, nil
	}
	if !own && !soon && s.hidden(d) {
		return rule.SilentError, why
	}
	return rule.DroppedError, why
}

const besides = "the same function returns the error of another such call"

// hidden tells whether a reader of the code would not notice that an error is lost. Whoever writes
// `_ = f()` or returns nil has thought of it, and is right more often than not.
func (c *context) hidden(d *facts.Drop) bool {
	switch d.Kind {
	case facts.Blank:
		return d.Restores || models.Match(c.models.Errors.Finishes, d.Callee)
	case facts.Partial:
		return false
	case facts.Ignored:
		return d.Claims
	default:
		return true
	}
}

// dropsOwn: `_ = f()` or `f()` for a function of the project, which counts if the project looks at the error elsewhere.
func dropsOwn(pkg *program.Package, d *facts.Drop) bool {
	return pkg.ID(d.Func) != program.None && (d.Kind == facts.Blank || d.Kind == facts.Unchecked)
}

// anywhere tells whether an error is worth a finding in a function that returns none, and so has
// nowhere to send it.
func (c *context) anywhere(d *facts.Drop) bool {
	switch d.Kind {
	case facts.Skipped, facts.Early, facts.Unflushed, facts.Unread:
		return true
	case facts.Partial: // the nil that a text from outside can lead to
		return d.Outer && d.Func == facts.None
	case facts.Unasked: // it says so when the query fails, and could say this too
		return d.Told && models.Match(c.models.Errors.Ends, d.Callee) && !models.Match(c.models.Errors.Seldom, d.Callee)
	default:
		return d.Restores
	}
}

// habitual is how often the same error is dropped when that is a decision, whether good or not.
const habitual = 3

// customDrops counts by function how often the project leaves out its error and uses the value.
func (c *context) customDrops() map[string]int {
	count := map[string]int{}
	for _, pkg := range c.Sorted() {
		for i := range pkg.Drops {
			if d := &pkg.Drops[i]; d.Kind == facts.Partial && d.NilUsed != "" && !d.Checked && !c.cannotFail(pkg, d) {
				count[d.Callee]++
			}
		}
	}
	return count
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

// named tells whether the project itself calls a function serious in its configuration.
func (s *seriousCalls) named(pkg *program.Package, d *facts.Drop) bool {
	id := pkg.ID(d.Func)
	return id != program.None && s.foreign[id] == s.Symbols[id].Name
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
			if from != program.None && s.foreign[from] == "" && (models.Match(c.models.Errors.Serious, name) || models.Match(c.models.Errors.Visible, name)) {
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
	if !direct && d.Kind != facts.Early && d.Kind != facts.Replaced && s.harmless(d) {
		return nil, false
	}
	switch d.Kind {
	case facts.Blank, facts.Unchecked:
		if s.named(pkg, d) {
			return nil, !d.Leaving && !d.Late && !s.cleansUpIn(pkg, d)
		}
		if !direct || d.Kept || copies.MatchString(d.Code) {
			return nil, false
		}
		if d.Restores {
			return []string{"it puts back what was there before, so a failure leaves neither"}, true
		}
		return nil, !d.Leaving && !prunes.MatchString(d.Code) && (!d.Late || models.Match(s.models.Errors.Finishes, d.Callee)) && !s.cleansUpIn(pkg, d) &&
			!removes.MatchString(d.Code) && !(d.Shown && models.Match(s.models.Errors.Prepares, d.Callee))
	case facts.Partial:
		return nil, !d.Fixed && s.givesNil(pkg, d)
	case facts.Ignored:
		if models.Match(s.models.Errors.Single, d.Callee) {
			return []string{"it also fails when there is no row, and the code does not ask which failure it is"}, d.Zero && !d.Hands && d.Tells
		}
		if d.Nearby && d.Func != facts.None && !d.Answers && !d.Hands {
			return []string{besides}, true
		}
		return nil, !d.Hands && (d.Claims && d.Func != facts.None || !d.Answers && !d.Shown && d.Tells && (direct || s.decodes(pkg, d)))
	case facts.Unread:
		// To show too little does no harm. To decide by it does.
		e := &s.models.Errors
		return nil, !d.Leaving && (models.Match(e.Holders, d.Callee) || d.Tested && models.Match(e.Counts, d.Callee) ||
			(d.Tested || d.CanReturn) && models.Match(e.Lists, d.Callee))
	case facts.Spawned:
		return nil, false
	case facts.Unasked:
		// A file that cannot be read to its end mostly looks like one without what is looked for.
		if models.Match(s.models.Errors.Seldom, d.Callee) && d.Searches {
			return nil, false
		}
		// The Close of an iterator mostly gives the error of the loop. That of sql.Rows does not.
		return nil, models.Match(s.models.Errors.Ends, d.Callee) || !d.Inside && !d.Closed
	default:
		return nil, true
	}
}

// copies finds files that hold nothing of their own: a cache, notes for whoever looks for a mistake,
// the number of a process.
var copies = regexp.MustCompile(`^(_ = )?os\.WriteFile\((?i:[^,]*(cache|failure|debug|diagnos|pid(path|file)))`)

// prunes finds `_ = db.Exec("DELETE ...")`: what is left over goes with the next try. A rollback comes
// after another failure, and without an index all is only slower.
var prunes = regexp.MustCompile("^_.*[(\"`]\\s*(?i:delete from|rollback|create (unique )?index)\\b")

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

// cannotFail tells whether the error comes from a function of the project that returns nil with
// this argument, or always, or what other such functions return.
func (c *context) cannotFail(pkg *program.Package, d *facts.Drop) bool {
	id := pkg.ID(d.Func)
	if id == program.None {
		return false
	}
	if body := c.Symbols[id].Body; body != nil && slices.ContainsFunc(d.Consts, func(a facts.SafeArg) bool { return slices.Contains(body.Safe, a) }) {
		return true
	}
	proc, ok := c.graph().ByFunc[id]
	return ok && c.errors().neverFails(proc)
}

func (c *context) dropped(pkg *program.Package, d *facts.Drop) *diag.Finding {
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
	code := cutText(d.Code, 80)
	f := &diag.Finding{
		Key: fmt.Sprintf("%s: %s", holder, cutText(d.Callee, 200)), At: program.Place(pkg, d.Pos),
		Fix:     fmt.Sprintf("in %s, return or handle the error of %s, or say in a comment why it does not matter", where, callee),
		LegitIf: "the error cannot happen or does not matter here",
	}
	switch d.Kind {
	case facts.Ignored:
		f.Message = fmt.Sprintf("%s reports success when %s fails", where, callee)
		f.Evidence = []string{fmt.Sprintf("`%s` does not use the error", code)}
		f.Fix = fmt.Sprintf("in %s, return the error, or say in a comment why a failure of %s is fine", where, callee)
		if d.Claims {
			f.Message = fmt.Sprintf("%s says that something was not found, whatever the error of %s is", where, callee)
			f.Fix = fmt.Sprintf("in %s, put the error of %s into the text, or ask for the failure that the text is about", where, callee)
		}
	case facts.Unasked:
		f.Message = fmt.Sprintf("%s never asks whether a failure has ended its loop", where)
		f.Evidence = []string{fmt.Sprintf("`%s` also stops when reading fails, and nothing calls `%s.Err()`", code, d.NilUsed)}
		f.Fix = fmt.Sprintf("in %s, return the error of `%s.Err()` after the loop", where, d.NilUsed)
		f.LegitIf = "a part of the input is good enough"
		if d.Inside {
			f.Evidence = []string{fmt.Sprintf("`%s` also stops when reading fails, and nothing calls `%s.Err()` after the loop; inside of it there is no error yet", code, d.NilUsed)}
		}
	case facts.Deferred:
		f.Message = fmt.Sprintf("%s stores an error in `%s` when it is over, and nobody reads it", where, d.NilUsed)
		f.Evidence = []string{fmt.Sprintf("`%s` runs in a deferred function, after the results are given away", code)}
		f.Fix = fmt.Sprintf("in %s, give the error a named result, and assign to that", where)
		if d.Shadowed {
			f.Evidence = append(f.Evidence, fmt.Sprintf("this `%s` is a variable of its own, and hides the result with the name", d.NilUsed))
			f.Fix = fmt.Sprintf("in %s, assign to the result `%s`, which a declaration with `:=` hides here", where, d.NilUsed)
		}
		f.LegitIf = "the error does not matter here"
	case facts.Early:
		f.Message = fmt.Sprintf("%s passes `%s` to the deferred %s before it has its value", where, d.NilUsed, callee)
		f.Evidence = []string{fmt.Sprintf("`%s` reads `%s` where it stands, and the code assigns to it later", code, d.NilUsed)}
		f.Fix = fmt.Sprintf("in %s, defer a function literal that makes the call", where)
		f.LegitIf = "the value from before is meant"
	case facts.Unread:
		f.Message = fmt.Sprintf("%s does not read the error of %s", where, callee)
		f.Evidence = []string{fmt.Sprintf("`%s` leaves its result unused, and the error is in the field `Error` of that", code)}
	case facts.Replaced:
		f.Message = fmt.Sprintf("%s returns the error of %s where `%s` is what went wrong", where, callee, d.NilUsed)
		f.Evidence = []string{fmt.Sprintf("`%s` gives nil when the cleaning up works, so the caller takes the failure for success", code)}
		f.Fix = fmt.Sprintf("in %s, return `%s`, joined with the error of %s if that matters", where, d.NilUsed, callee)
		f.LegitIf = "the failure is an answer here"
	case facts.Stale:
		f.Message = fmt.Sprintf("%s returns `%s` in a branch where it is always nil", where, d.NilUsed)
		f.Evidence = []string{fmt.Sprintf("the code has left with every other value of `%s` before `if %s`, so the caller takes this for success", d.NilUsed, code)}
		f.Fix = fmt.Sprintf("in %s, return an error that says what is wrong, or a plain nil if nothing is", where)
		f.LegitIf = "nil is meant"
	case facts.Once:
		f.Message = fmt.Sprintf("%s returns the error of `%s` to the first caller only", where, code)
		f.Evidence = []string{fmt.Sprintf("`%s` is a variable of the call: whoever calls again gets nil, though nothing has been set up", d.NilUsed)}
		f.Fix = "keep the error beside the `sync.Once`, or use `sync.OnceValue` or `sync.OnceValues`"
		f.LegitIf = "nobody calls it again after a failure"
	case facts.Unflushed:
		f.Message = fmt.Sprintf("%s never asks whether `%s` could write everything", where, d.NilUsed)
		f.Evidence = []string{fmt.Sprintf("`%s` returns nothing, and nothing calls `%s.Error()`", code, d.NilUsed)}
		f.Fix = fmt.Sprintf("in %s, return the error of `%s.Error()` after `%s.Flush()`", where, d.NilUsed, d.NilUsed)
		f.LegitIf = "a part of the output is good enough"
	case facts.Unchecked:
		f.Message = fmt.Sprintf("%s does not look at the error of %s", where, callee)
		f.Evidence = []string{fmt.Sprintf("`%s` leaves the result of the call unused", code)}
	case facts.Skipped:
		f.Message = fmt.Sprintf("%s does nothing when %s fails", where, callee)
		f.Evidence = []string{fmt.Sprintf("`%s` has an empty body", code)}
	case facts.Partial:
		f.Message = fmt.Sprintf("%s uses the nil that %s gives when it fails", where, callee)
		f.Evidence = []string{fmt.Sprintf("`%s` assigns the error to `_`, and the code goes on to use `%s`", code, d.NilUsed)}
		f.Fix = fmt.Sprintf("in %s, return or handle the error of %s before `%s` is used", where, callee, d.NilUsed)
		f.LegitIf = "the call cannot fail here"
	default:
		f.Message = fmt.Sprintf("%s drops the error of %s", where, callee)
		f.Evidence = []string{fmt.Sprintf("`%s` assigns the error to `_`", code)}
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
