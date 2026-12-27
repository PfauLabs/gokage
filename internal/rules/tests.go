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

// testFunc is a test that people maintain.
type testFunc struct {
	*facts.Test
	symbol *program.Symbol
	proc   program.ProcID
}

// examples are there to be read, and their tests to be run and looked at.
var examples = regexp.MustCompile(`(^|/)examples?/`)

func (c *context) tests() []testFunc {
	g := c.graph()
	var out []testFunc
	for _, pkg := range c.Sorted() {
		for i := range pkg.Tests {
			t := &pkg.Tests[i]
			s := c.Symbols[pkg.ID(t.Func)]
			if proc, ok := g.ByFunc[s.ID]; ok && s.Decl != nil && !s.File.Generated && !s.File.Copied {
				out = append(out, testFunc{t, s, proc})
			}
		}
	}
	return out
}

// upward marks the functions of the seeds and everything that calls them through code for tests,
// the functions around their literals included.
func upward(g *program.Graph, seeds []program.ProcID) []bool {
	marked := make([]bool, len(g.Procs))
	given := map[program.ProcID][]program.ProcID{} // who passes a function to a library
	for id, proc := range g.Procs {
		for _, s := range proc.Sites {
			for _, to := range s.Given {
				given[to] = append(given[to], program.ProcID(id))
			}
		}
	}
	isSeed := map[program.ProcID]bool{}
	for _, id := range seeds {
		isSeed[id] = true
	}
	stack := slices.Clone(seeds)
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		proc := g.Procs[id]
		if marked[id] {
			continue
		}
		marked[id] = true
		if !isSeed[id] && !proc.Test && !handlesTests(proc) {
			continue
		}
		if proc.Outer >= 0 {
			stack = append(stack, proc.Outer)
		}
		for _, s := range proc.In {
			stack = append(stack, s.Caller)
		}
		stack = append(stack, given[id]...)
	}
	return marked
}

// handlesTests tells whether a function works with something that makes a test fail.
func handlesTests(p *program.Proc) bool {
	return p.Tests || slices.ContainsFunc(p.Sites, func(s *program.Site) bool { return s.Tests })
}

// assertlessTest reports tests that no wrong result can make fail.
func assertlessTest(c *context) []*diag.Finding {
	g := c.graph()
	var seeds []program.ProcID
	for id, proc := range g.Procs {
		// must.Do(err) panics to check something, and nobody knows what a function does without a body.
		if proc.GivesUp && (proc.Test || c.isMust(proc.Symbol)) || proc.Unseen && (proc.Test || proc.Tests) ||
			slices.ContainsFunc(proc.Sites, func(s *program.Site) bool {
				return c.canFail(proc, s) || proc.Test && s.Exact && slices.ContainsFunc(s.Calls, func(id program.ProcID) bool {
					// main() ends the test with os.Exit. A function that returns nothing says what is wrong with a panic.
					return slices.ContainsFunc(g.Procs[id].Sites, c.exitsHere) || c.panicsOnly(g, id)
				})
			}) {
			seeds = append(seeds, program.ProcID(id))
		}
	}
	fails := upward(g, seeds)
	mockOnly := c.mockOnly()
	var out []*diag.Finding
	for _, t := range c.tests() {
		_, reported := mockOnly[t.symbol.ID] // by mock-only-test, and one finding is enough
		if !t.Idle && !t.ByHand && !t.Survives && !t.Waits && !t.Compiles && !examples.MatchString(t.symbol.File.Path) && !fails[t.proc] && !reported {
			out = append(out, c.assertlessFinding(t))
		}
	}
	return out
}

// panicsOnly tells whether a function returns nothing and panics on purpose, itself or in a function
// that it calls.
func (c *context) panicsOnly(g *program.Graph, id program.ProcID) bool {
	proc := g.Procs[id]
	if proc.Symbol == program.None || !returnsNothing(c.Symbols[proc.Symbol].Decl.Type) {
		return false
	}
	return proc.GivesUp || slices.ContainsFunc(proc.Sites, func(s *program.Site) bool {
		return s.Exact && slices.ContainsFunc(s.Calls, func(id program.ProcID) bool { return g.Procs[id].GivesUp })
	})
}

// returnsNothing reads the type of a function, such as "func(int,)()".
func returnsNothing(typ string) bool { return strings.HasSuffix(typ, ")()") }

// exitsHere tells whether a call ends the program.
func (c *context) exitsHere(s *program.Site) bool {
	return slices.ContainsFunc(s.Foreign, func(name string) bool { return models.Match(c.models.Logging.Exits, name) || name == "os.Exit" })
}

// isMust tells whether the name of a function says that it panics when something is wrong, as with
// must.Do and mustOpen.
func (c *context) isMust(id program.ID) bool {
	if id == program.None {
		return false
	}
	s := c.Symbols[id]
	return slices.Contains(words(s.Decl.Name), "must") || s.Pkg.Name == "must"
}

// canFail tells whether a call may end the test: it gets the test and does not belong to the
// functions that are known to do no harm, or nobody knows where it goes.
func (c *context) canFail(proc *program.Proc, s *program.Site) bool {
	if proc.Test && c.exitsHere(s) {
		return true
	}
	if slices.ContainsFunc(s.Foreign, func(name string) bool { return models.Match(c.models.Tests.Failing, name) }) {
		return true
	}
	for _, arg := range s.Args { // t.Fatal as a value
		for _, t := range arg.Targets {
			if t.Foreign != 0 {
				if name := proc.Pkg.Foreign[t.Foreign-1]; foreignPackage(name) == "testing" && !models.Match(c.models.Tests.Neutral, name) {
					return true
				}
			}
		}
	}
	if !s.Tests {
		return false
	}
	if len(s.Targets) == 1 && s.Targets[0].Method != 0 { // an interface of the project that stands for *testing.T
		return facts.Failing[c.Symbols[proc.Pkg.ID(s.Targets[0].Method-1)].Decl.Name] || len(s.Calls) == 0 && len(s.Values) > 0
	}
	return len(s.Foreign) == 0 && len(s.Calls) == 0 ||
		slices.ContainsFunc(s.Foreign, func(name string) bool { return !models.Match(c.models.Tests.Neutral, name) })
}

func (c *context) assertlessFinding(t testFunc) *diag.Finding {
	name := "`" + t.symbol.Decl.Name + "`"
	f := &diag.Finding{
		Key: t.symbol.Name, At: c.At(t.symbol.ID),
		Message: name + " checks nothing: only a panic can make it fail",
		Fix:     fmt.Sprintf("in %s, compare what the code gives with what it should give, and call `t.Errorf` if they differ; or delete the test", name),
		LegitIf: "it is enough that the code runs to the end (a comment in the test that says so, as in `must not panic`, silences the rule too)",
	}
	runs := map[program.ID]bool{}
	for _, i := range t.symbol.Out {
		if to := c.Symbols[c.Refs[i].To]; c.Refs[i].Access == facts.Call && to.Decl != nil && !to.File.Test {
			runs[to.ID] = true
		}
	}
	if len(runs) > 0 {
		f.Evidence = append(f.Evidence, "it runs "+listed(c.quoted(slices.Sorted(maps.Keys(runs))))+", and nothing it calls can fail the test")
	} else {
		f.Evidence = append(f.Evidence, "nothing it calls can fail the test")
	}
	return f
}

// mockOnlyTest reports tests that no change of production code can break: all they run is code
// for tests that nothing else uses, mocks, and libraries.
func mockOnlyTest(c *context) []*diag.Finding {
	mockOnly := c.mockOnly()
	var out []*diag.Finding
	for _, t := range c.tests() {
		if r, ok := mockOnly[t.symbol.ID]; ok {
			out = append(out, c.mockOnlyFinding(t, r))
		}
	}
	return out
}

// findMockOnly maps the tests that mock-only-test reports to what they use.
func (c *context) findMockOnly() map[program.ID]testReach {
	imported := map[string]bool{} // by production code
	for _, pkg := range c.ByPath {
		if !pkg.TestSupport {
			for _, path := range pkg.Imports {
				imported[path] = true
			}
		}
	}
	out := map[program.ID]testReach{}
	for _, t := range c.tests() {
		if t.Idle || t.ByHand || t.Compiles {
			continue
		}
		if r := c.testReach(t, imported); !r.production && !c.isKit(t, r) && !c.usesRegistered(t, r) {
			out[t.symbol.ID] = r
		}
	}
	return out
}

// usesRegistered tells whether a test calls a library that a package of the project tells about
// itself when it starts, as in sql.Register("minisql", &Driver{}) and sql.Open("minisql", "").
func (c *context) usesRegistered(t testFunc, r testReach) bool {
	told := map[string]bool{}
	for _, path := range slices.Concat([]string{strings.TrimSuffix(t.symbol.Pkg.Path, "_test")}, t.symbol.Pkg.Imports, t.symbol.Pkg.TestImports) {
		pkg := c.ByPath[path]
		if pkg == nil || pkg.TestSupport {
			continue
		}
		for _, call := range pkg.Calls {
			callee := pkg.Foreign[call.Callee]
			if call.From == facts.None && !pkg.Files[call.File].Test && models.Match(c.models.Tests.Registers, callee) {
				told[foreignPackage(callee)] = true
			}
		}
	}
	return slices.ContainsFunc(append([]program.ID{t.symbol.ID}, r.own...), func(id program.ID) bool {
		return slices.ContainsFunc(c.foreignCalls()[id], func(name string) bool { return told[foreignPackage(name)] })
	})
}

// isKit tells whether a test looks after code that other tests need.
func (c *context) isKit(t testFunc, r testReach) bool {
	return slices.ContainsFunc(r.own, func(id program.ID) bool {
		s := c.Symbols[id]
		return !c.isDouble(id) && (c.Names[s.Decl.Name] || slices.ContainsFunc(s.In, func(i int32) bool {
			from := c.Refs[i].From
			_, mine := slices.BinarySearch(r.own, from)
			return from != t.symbol.ID && !mine && from != s.Parent
		}))
	})
}

// testReach is what a test uses.
type testReach struct {
	// production: something in it can change with the production code or the world outside.
	production bool
	// own is the code for tests.
	own []program.ID
}

// isDouble tells whether a symbol is a mock or belongs to one.
func (c *context) isDouble(id program.ID) bool {
	s := c.Symbols[id]
	return isMock(s.Decl.Name) || s.Parent != program.None && isMock(c.Symbols[s.Parent].Decl.Name)
}

// testReach follows what a test uses through code for tests.
func (c *context) testReach(t testFunc, imported map[string]bool) testReach {
	base := strings.TrimSuffix(t.symbol.Pkg.Path, "_test")
	seen := map[program.ID]bool{t.symbol.ID: true}
	var r testReach
	for stack := []program.ID{t.symbol.ID}; len(stack) > 0; {
		s := c.Symbols[stack[len(stack)-1]]
		stack = stack[:len(stack)-1]
		if c.goesOutside(s, imported) {
			return testReach{production: true}
		}
		for _, i := range s.Out {
			to := c.Symbols[c.Refs[i].To]
			if to.Decl == nil {
				return testReach{production: true}
			}
			if !to.File.Test && (!to.Pkg.TestSupport || to.Pkg.Path == base || to.File.Generated) {
				// `x.(Plugin)` asks which types have the methods of the interface.
				if c.isData(to) && c.Refs[i].Access != facts.Tested {
					continue
				}
				return testReach{production: true}
			}
			if seen[to.ID] {
				continue
			}
			seen[to.ID] = true
			stack = append(stack, to.ID)
			if to.Decl.Kind != facts.Field {
				r.own = append(r.own, to.ID)
			}
			if to.Type != nil && !isMock(to.Decl.Name) {
				for _, child := range to.Children {
					if c.Symbols[child].Decl.Kind == facts.Method && !seen[child] {
						seen[child] = true
						stack = append(stack, child)
						r.own = append(r.own, child)
					}
				}
			}
		}
	}
	slices.Sort(r.own)
	return r
}

// isData tells whether a production symbol runs no code: an interface, or a struct without
// methods.
func (c *context) isData(s *program.Symbol) bool {
	kind := s.Decl.Kind
	return kind == facts.Field || kind == facts.InterfaceMethod ||
		kind == facts.TypeName && (s.Iface != nil || s.Type != nil && len(s.Type.Methods) == 0 && strings.HasPrefix(s.Decl.Type, "struct{"))
}

// goesOutside tells whether a function reads files, runs programs, shows a value to a library
// that looks at its fields and tags, or tries out a library that the production code uses.
func (c *context) goesOutside(s *program.Symbol, imported map[string]bool) bool {
	return slices.ContainsFunc(c.foreignCalls()[s.ID], func(name string) bool {
		pkg := foreignPackage(name)
		host, _, _ := strings.Cut(pkg, "/")
		return strings.Contains(host, ".") && imported[pkg] || models.Match(c.models.Tests.Outside, name) ||
			models.Match(c.models.Config.Formats, name) || models.Match(c.models.Config.Decoders, name)
	})
}

func (c *context) mockOnlyFinding(t testFunc, r testReach) *diag.Finding {
	name := "`" + t.symbol.Decl.Name + "`"
	f := &diag.Finding{
		Key: t.symbol.Name, At: c.At(t.symbol.ID),
		Message: name + " runs no production code of the project",
		Fix:     fmt.Sprintf("in %s, call the production code that the test is about; or delete the test", name),
		LegitIf: "the test is about code for tests, or about a library that the project relies on",
	}
	if len(r.own) > 0 {
		f.Evidence = append(f.Evidence, "all that it uses is code for tests: "+listed(c.quoted(r.own)))
	} else {
		f.Evidence = append(f.Evidence, "it calls nothing that the project declares")
	}
	return f
}

func (c *context) callsOutside() map[program.ID][]string {
	out := map[program.ID][]string{}
	for _, pkg := range c.Sorted() {
		for _, call := range pkg.Calls {
			if from := pkg.ID(call.From); from != program.None {
				out[from] = append(out[from], pkg.Foreign[call.Callee])
			}
		}
	}
	return out
}

// foreignPackage is the import path in "net/http.Get" and "(*net/http.Client).Do".
func foreignPackage(name string) string {
	if typ, _, ok := strings.Cut(strings.TrimLeft(name, "(*"), ")."); ok {
		name = typ
	}
	return name[:max(0, strings.LastIndexByte(name, '.'))]
}
