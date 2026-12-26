package rules

import (
	"fmt"
	"go/token"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// unwiredCode reports production code that no production code reaches.
func unwiredCode(c *context) []*diag.Finding {
	var out []*diag.Finding
	for _, k := range c.deadCode() {
		out = append(out, c.unwired(k.head, k.rest))
	}
	return out
}

// deadCode finds the symbols to delete, with what only they use.
func (c *context) deadCode() []cluster {
	// Helpers for the tests of other packages cannot live in _test.go files. What they use is
	// no junk either.
	live, tested := c.live(), c.reachableByTests()
	usual := c.conventions(live)
	var helpers []program.ID
	for _, s := range c.Symbols {
		if s.Handwritten() && !live[s.ID] && (s.Decl.Unused || usual[conventionOf(s)] || c.feedsMock(s) ||
			tested[s.ID] && (c.testedElsewhere(s) || c.testHelper(s) || c.showsField(s, live) || c.Exported(s) && template.MatchString(s.Pkg.Module))) {
			helpers = append(helpers, s.ID)
		}
	}
	live = c.reachableToo(live, helpers)
	// What lists that stay need stays with them, and so do the methods without which a type
	// would not fit an interface in a test or in `var _ I = T{}`.
	for _, s := range c.Symbols {
		if s.Handwritten() && !live[s.ID] && isValue(s.Decl.Kind) && !c.reportable(s, live) && !c.ofDeadType(s, live) {
			helpers = append(helpers, s.ID)
		}
	}
	for id := range c.fitting(live) {
		helpers = append(helpers, id)
	}
	slices.Sort(helpers)
	live = c.reachableToo(live, helpers)

	dead := map[program.ID]bool{}
	for _, s := range c.Symbols {
		if s.Handwritten() && !live[s.ID] && c.reportable(s, live) {
			dead[s.ID] = true
		}
	}
	return c.clusters(dead)
}

// showsField: tests look at the state of a living value through a method that only returns a
// field. Without it they would name the field, and nothing is won.
func (c *context) showsField(s *program.Symbol, live []bool) bool {
	return s.Decl.Kind == facts.Method && s.Parent != program.None && live[s.Parent] && s.Body != nil && s.Body.OneLine && s.Body.Logic == 0
}

// feedsMock: a method of a mock sets what another one gives back.
func (c *context) feedsMock(s *program.Symbol) bool {
	if s.Decl.Kind != facts.Method || s.Parent == program.None || !isMock(c.Symbols[s.Parent].Decl.Name) {
		return false
	}
	return slices.ContainsFunc(s.Out, func(i int32) bool {
		r := &c.Refs[i]
		to := c.Symbols[r.To]
		return (r.Access == facts.Write || r.Element) && to.Decl != nil && to.Decl.Kind == facts.Field && to.Parent == s.Parent &&
			slices.ContainsFunc(to.In, func(j int32) bool { return c.Refs[j].Access == facts.Read && c.Refs[j].From != s.ID })
	})
}

// ofDeadType: constants do not keep a type that nothing but them uses.
func (c *context) ofDeadType(s *program.Symbol, live []bool) bool {
	id, ok := c.ByName[s.Decl.Type]
	return s.Decl.Kind == facts.Const && ok && !live[id]
}

func isValue(k facts.Kind) bool { return k == facts.Const || k == facts.Var || k == facts.TypeName }

// fitting finds the methods of live types that some conversion to an interface of the project
// asks for, in tests as well.
func (c *context) fitting(live []bool) map[program.ID]bool {
	out := map[program.ID]bool{}
	fit := func(id program.ID, wanted func(name string) bool) {
		typ := c.Symbols[id]
		if !live[id] || typ.Type == nil {
			return
		}
		for _, m := range typ.Type.Methods {
			if m.Decl != facts.None && wanted(m.Name) {
				out[typ.Pkg.ID(m.Decl)] = true
			}
		}
	}
	for _, pkg := range c.Sorted() {
		for _, v := range pkg.Conversions {
			if v.Type == facts.None || v.Interface == facts.None || !v.Direct {
				continue
			}
			if iface := c.Symbols[pkg.ID(v.Interface)].Iface; iface != nil {
				fit(pkg.ID(v.Type), func(name string) bool {
					return slices.ContainsFunc(iface.Methods, func(want facts.Signature) bool { return want.Name == name })
				})
			}
		}
		for _, v := range pkg.Blanks {
			if v.Type != facts.None {
				fit(pkg.ID(v.Type), func(name string) bool { return slices.Contains(v.Methods, name) })
			}
		}
	}
	return out
}

// minConvention is the number of packages that must declare the same name to make it a custom.
const minConvention = 5

// conventions finds what every package of its kind declares, such as `func Resource(string)
// schema.GroupResource` in each package of an API, if some package has a use for it. Whoever
// adds one more package copies the file as a whole.
func (c *context) conventions(live []bool) map[string]bool {
	packages := map[string]map[*program.Package]bool{}
	used := map[string]bool{}
	for _, s := range c.Symbols {
		if s.Decl == nil || s.Test {
			continue
		}
		if name := conventionOf(s); name != "" {
			if packages[name] == nil {
				packages[name] = map[*program.Package]bool{}
			}
			packages[name][s.Pkg] = true
			used[name] = used[name] || live[s.ID]
		}
	}
	maps.DeleteFunc(used, func(name string, live bool) bool { return !live || len(packages[name]) < minConvention })
	return used
}

// conventionOf is the exported name of a function, a variable or a constant with its type.
func conventionOf(s *program.Symbol) string {
	if s.Decl.Kind != facts.Func && s.Decl.Kind != facts.Var && s.Decl.Kind != facts.Const || !token.IsExported(s.Decl.Name) {
		return ""
	}
	return s.Decl.Name + " " + s.Decl.Type
}

// template finds modules that other projects start from. What they have in stock is for those.
var template = regexp.MustCompile(`(?i)(^|[/._-])(starter|template|boilerplate|scaffold|skeleton)s?($|[/._-])`)

// testedElsewhere: what the tests of another package use cannot move into a _test.go file.
func (c *context) testedElsewhere(s *program.Symbol) bool {
	return slices.ContainsFunc(s.In, func(i int32) bool {
		r := &c.Refs[i]
		return r.Test && r.Access != facts.Assertion && strings.TrimSuffix(r.Pkg.Path, "_test") != s.Pkg.Path
	})
}

// testHelper tells whether production files hold the symbol, or the type it belongs to, for
// the sake of tests.
func (c *context) testHelper(s *program.Symbol) bool {
	if s.Parent != program.None && c.Symbols[s.Parent].Decl != nil && c.testHelper(c.Symbols[s.Parent]) {
		return true
	}
	file := strings.TrimSuffix(path.Base(s.File.Path), ".go")
	return s.Decl.TakesTest || s.Decl.Kept || isMock(s.Decl.Name) || isMock(file) ||
		slices.ContainsFunc(append(words(file), words(s.Decl.Name)...), func(w string) bool { return strings.HasPrefix(w, "test") })
}

// reportable leaves out what other findings cover and lists that are complete on purpose.
func (c *context) reportable(s *program.Symbol, live []bool) bool {
	switch s.Decl.Kind {
	case facts.Func:
		return true
	case facts.TypeName:
		// `var _ I = T{}` is what some interfaces are for.
		return !c.inAliasList(s, live) &&
			(s.Iface == nil || !slices.ContainsFunc(s.In, func(i int32) bool { return c.Refs[i].Access == facts.Assertion }))
	case facts.Method:
		return s.Parent != program.None && live[s.Parent] // else the type is the finding
	case facts.Var:
		return s.Decl.CutEnd > 0 && (s.Decl.Group == 0 || !c.inList(s) || !c.named(s))
	case facts.Const:
		return s.Decl.CutEnd > 0 && (s.Decl.Group == 0 || c.leftOver(s, live))
	case facts.Field, facts.InterfaceMethod:
	}
	return false
}

// inAliasList: a file that hands on the types of another package does so for all that belong
// together.
func (c *context) inAliasList(s *program.Symbol, live []bool) bool {
	return s.Decl.Alias && slices.ContainsFunc(s.Pkg.Decls, func(d facts.Decl) bool {
		return d.Alias && d.Pos.File == s.Decl.Pos.File && live[s.Pkg.ID(d.Key)]
	})
}

// inList: a group of variables with one type is a list, such as all error codes, and complete
// on purpose.
func (c *context) inList(s *program.Symbol) bool {
	n := 0
	for _, d := range s.Pkg.Decls {
		if d.Kind == facts.Var && d.Group == s.Decl.Group && d.Pos.File == s.Decl.Pos.File && d.Type == s.Decl.Type && d.Type != "error" {
			n++
		}
	}
	return n >= 3
}

// named tells whether any code uses the symbol, tests included.
func (c *context) named(s *program.Symbol) bool {
	return slices.ContainsFunc(s.In, func(i int32) bool { return c.Refs[i].Access != facts.Assertion })
}

// leftOver finds the one constant that nothing uses in a group whose others are all in use. If
// it has no type of its own and its name starts with another word than theirs, the group is no
// list that somebody wanted complete.
func (c *context) leftOver(s *program.Symbol, live []bool) bool {
	if strings.Contains(s.Decl.Type, ".") || c.named(s) {
		return false
	}
	others := 0
	first := firstWord(s.Decl.Name)
	for _, d := range s.Pkg.Decls {
		if d.Kind != facts.Const || d.Group != s.Decl.Group || d.Pos.File != s.Decl.Pos.File || d.Key == s.Decl.Key {
			continue
		}
		if !live[s.Pkg.ID(d.Key)] || firstWord(d.Name) == first {
			return false
		}
		others++
	}
	return others >= 2
}

// firstWord gives a name without letters, such as _1, as it is.
func firstWord(name string) string { return append(words(name), name)[0] }

// cluster is dead code that hangs together: only the rest and the head use the rest.
type cluster struct {
	head *program.Symbol
	rest []program.ID
}

// clusters groups dead symbols under the ones that no other dead code uses.
func (c *context) clusters(dead map[program.ID]bool) []cluster {
	owner := func(id program.ID) program.ID { // methods of a dead type count as the type
		if p := c.Symbols[id].Parent; !dead[id] && p != program.None && dead[p] {
			return p
		}
		return id
	}
	uses := func(id program.ID) []program.ID {
		var out []program.ID
		for _, from := range append([]program.ID{id}, methodsOf(c, c.Symbols[id])...) {
			for _, i := range c.Symbols[from].Out {
				if r := &c.Refs[i]; dead[owner(r.To)] && owner(r.To) != id {
					out = append(out, owner(r.To))
				}
			}
		}
		return out
	}
	users := map[program.ID][]program.ID{}
	ids := slices.Sorted(maps.Keys(dead))
	for _, id := range ids {
		for _, to := range uses(id) {
			users[to] = append(users[to], id)
		}
	}
	// Heads come first; what is left after them uses itself in a circle.
	slices.SortStableFunc(ids, func(a, b program.ID) int {
		switch {
		case users[a] == nil && users[b] != nil:
			return -1
		case users[a] != nil && users[b] == nil:
			return 1
		}
		return 0
	})
	taken := map[program.ID]bool{}
	var out []cluster
	for _, id := range ids {
		if taken[id] {
			continue
		}
		taken[id] = true
		var rest []program.ID
		for stack := uses(id); len(stack) > 0; {
			next := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if !taken[next] {
				taken[next] = true
				rest = append(rest, next)
				stack = append(stack, uses(next)...)
			}
		}
		// What another head uses as well cannot go with this one. It is found when both are gone.
		for before := -1; before != len(rest); {
			before = len(rest)
			rest = slices.DeleteFunc(rest, func(r program.ID) bool {
				return slices.ContainsFunc(users[r], func(u program.ID) bool { return u != id && !slices.Contains(rest, u) })
			})
		}
		out = append(out, cluster{c.Symbols[id], rest})
	}
	return out
}

func (c *context) unwired(s *program.Symbol, rest []program.ID) *diag.Finding {
	name := "`" + c.Display(s.ID) + "`"
	f := &diag.Finding{Key: s.Name, At: c.At(s.ID)}
	var tests []*program.Ref
	tested := s.ID
	all := append([]program.ID{s.ID}, rest...)
	for _, id := range all {
		if len(tests) > 0 {
			break // the rest counts only when the tests do not name the head
		}
		tested = id
		for _, m := range append([]program.ID{id}, methodsOf(c, c.Symbols[id])...) {
			for _, i := range c.Symbols[m].In {
				if r := &c.Refs[i]; r.Test {
					tests = append(tests, r)
				}
			}
		}
	}
	expected := c.expected(all)
	also := ""
	if len(rest) > 0 {
		names := listed(c.quoted(rest))
		f.Evidence = append(f.Evidence, "nothing else uses "+names)
		also = ", with " + names
	}
	if len(tests) > 0 {
		what := diag.Counted(len(tests), "test reference")
		if tested != s.ID {
			what += " to `" + c.Display(tested) + "`"
		}
		f.Message = fmt.Sprintf("%s is only used by tests (%s)", name, what)
		f.Evidence = append([]string{fmt.Sprintf("%s and no production use; the first is at %s", what, refPlace(tests[0]))}, f.Evidence...)
		f.Fix = fmt.Sprintf("delete %s%s, and change the tests that use it; or call it from production code", name, also)
		if len(rest) == 0 && !slices.ContainsFunc(tests, func(r *program.Ref) bool { return r.Pkg != s.Pkg }) {
			f.Fix = fmt.Sprintf("delete %s, or move it into a _test.go file if the tests need it; or call it from production code", name)
		}
	} else {
		blanks, constants := c.blanks(all), c.constantsOf(all)
		f.Message = name + " is never used"
		why := "no code of the project uses it, tests included"
		if len(expected) > 0 {
			why = "no code of the project makes a value of it, tests included"
		}
		if len(blanks) > 0 {
			why += fmt.Sprintf("; `var _ =` at %s only keeps the compiler quiet", blanks[0].place)
		}
		f.Evidence = append([]string{why}, f.Evidence...)
		f.Fix = fmt.Sprintf("delete %s%s; or call it from production code", name, also)
		if s.Decl.Runs {
			f.Evidence = append(f.Evidence, "its value comes from a call that may do more than that")
			f.Fix = fmt.Sprintf("delete %s if its initializer has no other effect; else move the call to where its effect belongs, or write `var _ =` instead of the name", name)
		} else if len(expected) == 0 && len(constants) == 0 { // a list of constants is for a person to take apart
			f.Edits = c.deletion(all, blanks)
		}
		if len(constants) > 0 {
			f.Evidence = append(f.Evidence, "only its own constants name it: "+listed(c.quoted(constants)))
			f.Fix = fmt.Sprintf("delete %s with its constants%s; or call it from production code", name, also)
		}
	}
	if len(expected) > 0 {
		f.Evidence = append(f.Evidence, "code asks for a value of it at "+firstPlaces(expected))
		f.Fix = fmt.Sprintf("delete %s%s and the code that handles it; or make the value where the case arises", name, also)
	}
	if n := len(methodsOf(c, s)); n > 0 {
		f.Evidence = append(f.Evidence, "its "+diag.Counted(n, "method")+" would go with it")
	}
	f.LegitIf = name + " is used where gokage cannot see, such as by reflection, through a plugin or in another build configuration"
	return f
}

func methodsOf(c *context, s *program.Symbol) []program.ID {
	var out []program.ID
	for _, id := range s.Children {
		if d := c.Symbols[id].Decl; d != nil && d.Kind == facts.Method {
			out = append(out, id)
		}
	}
	return out
}

// blank is a `var _ = ...` that names dead code.
type blank struct {
	place string
	edit  diag.Edit
}

func (c *context) blanks(dead []program.ID) []blank {
	var out []blank
	for _, pkg := range c.Sorted() {
		for _, v := range pkg.Blanks {
			if slices.ContainsFunc(v.Uses, func(k facts.Key) bool { return slices.Contains(dead, pkg.ID(k)) }) {
				file := pkg.Files[v.File].Path
				out = append(out, blank{fmt.Sprintf("%s:%d", file, v.Line), diag.Edit{File: file, Start: v.CutStart, End: v.CutEnd}})
			}
		}
	}
	return out
}

// constantsOf finds the constants, themselves unused, whose type is among the dead symbols.
func (c *context) constantsOf(dead []program.ID) []program.ID {
	var out []program.ID
	for _, id := range dead {
		for _, i := range c.Symbols[id].In {
			if from := c.Refs[i].From; from != program.None && !slices.Contains(dead, from) && !slices.Contains(out, from) &&
				c.Symbols[from].Decl != nil && c.Symbols[from].Decl.Kind == facts.Const {
				out = append(out, from)
			}
		}
	}
	return out
}

// expected lists the places where production code that stays asks whether a value has one of
// the dead types.
func (c *context) expected(dead []program.ID) []string {
	var out []string
	for _, id := range dead {
		for _, i := range c.Symbols[id].In {
			r := &c.Refs[i]
			from := r.From
			if from != program.None && c.Symbols[from].Parent != program.None && slices.Contains(dead, c.Symbols[from].Parent) {
				from = c.Symbols[from].Parent
			}
			if r.Access == facts.Tested && !r.Test && !slices.Contains(dead, from) {
				out = append(out, refPlace(r))
			}
		}
	}
	return out
}

// deletion removes declarations, types with their methods, and the blank variables that name
// them. It gives nothing if one of them cannot go alone.
func (c *context) deletion(ids []program.ID, blanks []blank) []diag.Edit {
	var edits []diag.Edit
	for _, id := range ids {
		for _, m := range append([]program.ID{id}, methodsOf(c, c.Symbols[id])...) {
			sym := c.Symbols[m]
			if sym.Decl.CutEnd == 0 || sym.Decl.Runs {
				return nil
			}
			edits = append(edits, diag.Edit{File: sym.File.Path, Start: sym.Decl.CutStart, End: sym.Decl.CutEnd})
		}
	}
	for _, v := range blanks {
		edits = append(edits, v.edit)
	}
	return edits
}

// withoutPublic is the same program as if nobody else imported it.
func (c *context) withoutPublic() *context {
	private := *c
	private.Program = c.Program.Private()
	private.live = sync.OnceValue(private.reachable)
	return &private
}

// spared gives the names of the dead code that is public and so not in the findings, by module.
func (c *context) spared(findings []*diag.Finding, dead []cluster) map[string][]string {
	known := map[string]bool{}
	for _, f := range findings {
		known[f.Key] = true
	}
	out := map[string][]string{}
	for _, k := range dead {
		if s := k.head; !known[s.Name] {
			out[s.Pkg.Module] = append(out[s.Pkg.Module], c.Display(s.ID))
		}
	}
	return out
}
