package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// call is a direct call of a function of the project.
type call struct {
	*facts.Site
	pkg  *program.Package
	test bool
}

// value is what the call passes for the i-th parameter.
func (c call) value(i int) facts.Value {
	for _, v := range c.Values {
		if int(v.Index) == i {
			return v
		}
	}
	return facts.Value{Index: int32(i)}
}

// directCalls finds the calls that name their function.
func (c *context) directCalls() map[program.ID][]call {
	out := map[program.ID][]call{}
	for _, pkg := range c.Sorted() {
		for i := range pkg.Sites {
			s := &pkg.Sites[i]
			if len(s.Targets) == 1 && s.Targets[0].Func != 0 && s.File >= 0 {
				id := pkg.ID(s.Targets[0].Func - 1)
				out[id] = append(out[id], call{s, pkg, pkg.TestSupport || pkg.Files[s.File].Test})
			}
		}
	}
	return out
}

// adjustable tells whether the signature of a function can change with nothing but its calls:
// it is no public API, no interface or function type asks for it, no code outside the analysis
// names it, and every call is known.
func (c *context) adjustable(s *program.Symbol) bool {
	if s.Decl == nil || s.Decl.Kind != facts.Func && s.Decl.Kind != facts.Method || !s.Handwritten() || !c.live()[s.ID] ||
		c.IsPublic(s) || s.Decl.Bound || s.Decl.Kept || s.File.Constrained || c.Names[s.Decl.Name] || c.asked()[s.ID] {
		return false
	}
	calls := 0
	for _, i := range s.In {
		switch c.Refs[i].Access {
		case facts.Call:
			calls++
		case facts.Assertion:
		default:
			return false
		}
	}
	// Code behind a constant condition is no code for the SSA form, so its calls are missing.
	return len(c.calls()[s.ID]) >= calls
}

// callsFor lists the calls that decide what a parameter gets. A function that calls itself and
// passes the parameter on as it is decides nothing.
func (c *context) callsFor(s *program.Symbol, param int) []call {
	return slices.DeleteFunc(slices.Clone(c.calls()[s.ID]), func(o call) bool {
		v := o.value(param)
		return v.Kind == facts.Forwarded && int(v.Param) == param && o.pkg.ID(o.pkg.Procs[o.Proc].Func) == s.ID
	})
}

func production(calls []call) int {
	n := 0
	for _, o := range calls {
		if !o.test {
			n++
		}
	}
	return n
}

// whereCalled lists calls, those of production code first.
func whereCalled(calls []call) string {
	calls = slices.Clone(calls)
	slices.SortStableFunc(calls, func(a, b call) int {
		switch {
		case !a.test && b.test:
			return -1
		case a.test && !b.test:
			return 1
		}
		return 0
	})
	places := make([]string, len(calls))
	for i, o := range calls {
		places[i] = fmt.Sprintf("%s:%d:%d", o.pkg.Files[o.File].Path, o.Line, o.Column)
	}
	return firstPlaces(places)
}

// minFamily is how many other functions have to share a parameter to make it a convention.
const minFamily = 2

// sibling describes a parameter with what its function shares with others.
type sibling struct {
	parent     program.ID
	file, word string
	name, typ  string
}

// siblingsOf: other methods of the type or functions in the same file with such a parameter, or
// functions whose names start with the same word, as in NewCmdList(f, runF).
func siblingsOf(s *program.Symbol, p facts.Param) []sibling {
	if s.Decl.Kind == facts.Method {
		return []sibling{{parent: s.Parent, name: p.Name, typ: p.Type}}
	}
	out := []sibling{{parent: program.None, file: s.File.Path, name: p.Name, typ: p.Type}}
	if all := words(s.Decl.Name); len(all) > 0 {
		out = append(out, sibling{parent: program.None, word: all[0], name: p.Name})
	}
	return out
}

func (c *context) countSiblings() map[sibling]int {
	out := map[sibling]int{}
	for _, s := range c.Symbols {
		if s.Decl != nil && !s.Test {
			for _, p := range s.Decl.Params {
				for _, k := range siblingsOf(s, p) {
					out[k]++
				}
			}
		}
	}
	return out
}

// ends are the names of parameters that make sense only together.
var ends = [][2]string{{"min", "max"}, {"lo", "hi"}, {"low", "high"}, {"x", "y"}, {"width", "height"}, {"start", "end"}, {"from", "to"}}

// inPair tells whether a parameter is one of two ends, as in clamp(v, lo, hi) or
// check(v, minLen, maxLen).
func inPair(params []facts.Param, param int) bool {
	own := words(params[param].Name)
	return slices.ContainsFunc(params, func(p facts.Param) bool {
		other := words(p.Name)
		if p.Type != params[param].Type || len(own) != len(other) {
			return false
		}
		for i := range own {
			if own[i] != other[i] {
				return slices.Equal(own[i+1:], other[i+1:]) &&
					(slices.Contains(ends, [2]string{own[i], other[i]}) || slices.Contains(ends, [2]string{other[i], own[i]}))
			}
		}
		return false
	})
}

// twins tells whether two names differ in one word, in a number or in what follows: getString
// and getBool, newAction and newSharedAction, append2 and append4, Start and StartLoop.
func twins(a, b string) bool {
	x, y := words(a), words(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if strings.EqualFold(a, b) || len(x) == 0 {
		return false // the exported form of the same function
	}
	same := 0
	for same < len(x) && x[same] == y[same] {
		same++
	}
	rest := 0
	for rest < len(x)-same && x[len(x)-1-rest] == y[len(y)-1-rest] {
		rest++
	}
	return same == len(x) || len(x) > 1 && same+rest >= len(x)-1 && len(y)-len(x) <= 1
}

// hasTwin tells whether a function of the package with nearly the same name has the parameter,
// and its calls do not agree on the value either.
func (c *context) hasTwin(s *program.Symbol, param int) bool {
	return slices.ContainsFunc(s.Pkg.Decls, func(d facts.Decl) bool {
		if d.Kind != s.Decl.Kind || d.Name == s.Decl.Name || !twins(s.Decl.Name, d.Name) {
			return false
		}
		i := slices.IndexFunc(d.Params, func(p facts.Param) bool { return p.Name == s.Decl.Params[param].Name })
		if i < 0 {
			return false
		}
		value, _ := c.invariant(c.Symbols[s.Pkg.ID(d.Key)], i)
		return value == ""
	})
}

// conventional tells whether a parameter is there because its siblings have it.
func (c *context) conventional(s *program.Symbol, param int) bool {
	if inPair(s.Decl.Params, param) || c.hasTwin(s, param) {
		return true
	}
	return slices.ContainsFunc(siblingsOf(s, s.Decl.Params[param]), func(k sibling) bool { return c.siblings()[k] > minFamily })
}

// invariantArgument reports parameters that every call leaves empty, or sets to the same bool.
// Part of the function serves no call then. A text or a number that all calls share says less:
// `setHeader(req, "Accept")` is as general as it reads. So is 0 in `pad(buf, 0)`: it counts as
// empty only if the function checks for it.
func invariantArgument(c *context) []*diag.Finding {
	var out []*diag.Finding
	for _, s := range c.Symbols {
		if s.Decl == nil || len(s.Decl.Params) == 0 || !c.adjustable(s) {
			continue
		}
		for i := range s.Decl.Params {
			if value, calls := c.invariant(s, i); value != "" && !c.conventional(s, i) {
				out = append(out, c.invariantParam(s, i, value, calls))
			}
		}
	}
	return out
}

// nothing is what a call passes that leaves out the variadic parameter.
const nothing = "nothing"

// invariant is the empty value or the bool that every call passes for a parameter, "" if there
// is none.
func (c *context) invariant(s *program.Symbol, param int) (string, []call) {
	p := s.Decl.Params[param]
	calls := c.callsFor(s, param)
	if p.Name == "" || p.Name == "_" || len(calls) < 2 || production(calls) == 0 {
		return "", nil
	}
	first := calls[0].value(param)
	if slices.ContainsFunc(calls, func(o call) bool {
		v := o.value(param)
		return v.Kind != first.Kind || v.Text != first.Text || v.Type != first.Type
	}) {
		return "", nil
	}
	variadic := strings.HasPrefix(p.Type, "...")
	switch {
	case variadic:
		if p.Type != "...any" && first.Kind == facts.ZeroValue && p.Checked {
			return nothing, calls // formats take any arguments
		}
	case first.Kind == facts.ZeroValue && first.Text == "nil", first.Kind == facts.Literal && first.Text == `""`:
		return first.Text, calls
	case first.Kind == facts.Literal && first.Text == "0":
		if p.Checked {
			return first.Text, calls
		}
	case first.Kind == facts.Literal && (first.Text == "true" || first.Text == "false"):
		if len(s.Decl.Params) > 1 { // else it is a setter
			return first.Text, calls
		}
	}
	return "", nil
}

func (c *context) invariantParam(s *program.Symbol, param int, value string, calls []call) *diag.Finding {
	p := s.Decl.Params[param]
	name := "`" + c.Display(s.ID) + "`"
	f := &diag.Finding{
		Key: s.Name + " " + p.Name, At: c.At(s.ID),
		LegitIf: fmt.Sprintf("a call that passes something else for `%s` is about to come", p.Name),
	}
	where := whereCalled(calls)
	if n := len(calls) - production(calls); n > 0 {
		where += fmt.Sprintf(" (%d in tests)", n)
	}
	if value == nothing {
		f.Message = fmt.Sprintf("no call of %s passes anything for `%s`", name, p.Name)
		f.Fix = fmt.Sprintf("delete the parameter `%s` of %s and the code that handles it", p.Name, name)
	} else {
		f.Message = fmt.Sprintf("every call of %s passes `%s` for `%s`", name, value, p.Name)
		f.Fix = fmt.Sprintf("delete the parameter `%s` of %s and the code that only another value reaches", p.Name, name)
	}
	f.Evidence = []string{diag.Counted(len(calls), "call") + ": " + where}
	return f
}

// param names a parameter of a function.
type param struct {
	fn    program.ID
	index int
}

// forwarded maps a parameter to those of other functions that it is passed on to as it is.
func (c *context) forwarded() map[param][]param {
	out := map[param][]param{}
	for fn, calls := range c.calls() {
		for _, o := range calls {
			for _, v := range o.Values {
				if from := o.pkg.ID(o.pkg.Procs[o.Proc].Func); v.Kind == facts.Forwarded && from != program.None {
					at := param{from, int(v.Param)}
					out[at] = append(out[at], param{fn, int(v.Index)})
				}
			}
		}
	}
	return out
}
