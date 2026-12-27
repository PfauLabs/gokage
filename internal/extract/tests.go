package extract

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/ssa"

	"github.com/PfauLabs/gokage/internal/facts"
)

// survives finds what people write above tests that have nothing to compare.
var survives = regexp.MustCompile(`(?i)panic|crash|\brac(e|es|y)\b|compil|deadlock|\bhang|\bleak|smoke|coverage|\bblock(s|ed|ing)?\b|segfault|overflow|infinite|terminat` +
	`|\bnil\b|\bidempotent|\bused to\b|no[- ]?ops?\b|no[- ]assert|\b(must|should|does|do|can|will)( not|n't) (fail|error|die|throw)|without (error|failing|dying)|\b(implement|intentional|informational|on purpose|without (any )?issue|callable)|just (runs?|calls?|makes? sure|exercises?)`)

// harmless does the same in names and comments. In a string such words complain about a result, as
// in t.Logf("got %s twice", subject).
var harmless = regexp.MustCompile(`(?i)\bsafe(ly)?\b|\btwice\b|\brobust|\btolera|\bsurviv|\bswallow|\bunsupported\b|\brepeatabl|\bstress\b|\bdegenerate\b|\bcompat|\bmust not\b|\bnot (stop|break)\b`)

// ofType: such a test is about a type, and the compiler does most of it.
var ofType = regexp.MustCompile(`\bComparable\b`)

// tests writes down the tests of a file.
func (b *builder) tests(s *source) {
	if !s.test {
		return
	}
	for _, d := range s.ast.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") {
			continue
		}
		o, ok := b.Info.Defs[fn.Name].(*types.Func)
		if !ok || canon(o.Signature()) != "func(*testing.T,)()" {
			continue
		}
		t := facts.Test{Func: b.key(b.symbol(o))}
		if !b.failsItself(fn.Body) { // else nobody asks what the test says about itself
			t.Survives = b.saysSurvives(s, fn) || b.meetsNothing(fn)
		}
		t.Compiles = ofType.MatchString(spaced(fn.Name.Name))
		t.Idle = true
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.GoStmt, *ast.SelectStmt:
				t.Waits = true
			case *ast.ForStmt: // `for !done() { time.Sleep(pause) }` never ends if nothing happens
				t.Waits = t.Waits || n.Cond != nil && b.sleeps(n.Body)
			case *ast.ValueSpec: // `var _ I = T{}` is for the compiler
				t.Compiles = t.Compiles || n.Names[0].Name == "_"
			case *ast.IfStmt:
				t.ByHand = t.ByHand || b.asksFlag(n)
			case *ast.Ident: // a mock that keeps the test in a field ends it when something is wrong
				if v, ok := b.Info.Defs[n].(*types.Var); ok {
					t.Survives = t.Survives || b.keepsTest(v.Type())
				}
			case *ast.CompositeLit:
				t.Survives = t.Survives || b.keepsTest(b.Info.TypeOf(n))
			case *ast.AssignStmt: // another test reads the variable
				for _, to := range n.Lhs {
					if id, ok := to.(*ast.Ident); ok && n.Tok == token.ASSIGN {
						v, ok := b.Info.Uses[id].(*types.Var)
						t.Survives = t.Survives || ok && packageLevel(v) && v.Pkg() == b.Types && s.tok == b.Fset.File(v.Pos())
					}
				}
			case *ast.UnaryExpr:
				t.Waits = t.Waits || n.Op == token.ARROW
			case *ast.BasicLit: // the path of the module, for a program that the test builds
				t.Compiles = t.Compiles || n.Kind == token.STRING && b.Module != "" && strings.Contains(n.Value, b.Module)
			case *ast.SelectorExpr: // unsafe.Sizeof(T{}) is about the layout of a type
				id, ok := n.X.(*ast.Ident)
				t.Compiles = t.Compiles || ok && id.Name == "unsafe"
			case *ast.CallExpr:
				t.Survives = t.Survives || b.runsVariable(n)
				t.Idle = false
				if callee := b.callee(n); callee != nil {
					switch callee.FullName() {
					case "(*sync.WaitGroup).Wait":
						t.Waits = true
					case "os.Getenv", "os.LookupEnv":
						t.ByHand = true
					}
				}
			}
			return true
		})
		t.Idle = t.Idle || b.skips(fn.Body.List)
		b.out.Tests = append(b.out.Tests, t)
	}
}

// keepsTest tells whether a struct of the project has a field that can make a test fail.
func (b *builder) keepsTest(t types.Type) bool {
	named := namedOf(t)
	if named == nil || named.Obj().Pkg() == nil || !b.Own(named.Obj().Pkg()) { // error has no package
		return false
	}
	fields, ok := named.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for f := range fields.Fields() {
		if isTestHandle(f.Type()) {
			return true
		}
	}
	return false
}

// runsVariable finds `t.Run(name, test)`: what test does is written elsewhere.
func (b *builder) runsVariable(call *ast.CallExpr) bool {
	fn := b.callee(call)
	if fn == nil || fn.FullName() != "(*testing.T).Run" || len(call.Args) != 2 {
		return false
	}
	id, ok := call.Args[1].(*ast.Ident)
	v, isVar := b.Info.Uses[id].(*types.Var)
	return ok && isVar && !packageLevel(v)
}

// asksFlag finds `if !*results { t.Skip() }`: somebody has to pass the flag to run the test.
func (b *builder) asksFlag(branch *ast.IfStmt) bool {
	not, ok := branch.Cond.(*ast.UnaryExpr)
	if !ok || not.Op != token.NOT {
		return false
	}
	flag, ok := ast.Unparen(not.X).(*ast.StarExpr)
	if !ok {
		return false
	}
	id, ok := flag.X.(*ast.Ident)
	return ok && packageLevel(b.Info.Uses[id]) && b.skips(branch.Body.List)
}

// failsItself tells whether a test calls t.Error, t.Fatal or the like itself.
func (b *builder) failsItself(body *ast.BlockStmt) bool {
	return contains(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		return ok && facts.Failing[sel.Sel.Name] && isTestHandle(b.Info.TypeOf(sel.X))
	})
}

// saysSurvives tells whether the name of a test, a comment or a string in it says that it is
// enough to get to the end.
func (b *builder) saysSurvives(s *source, fn *ast.FuncDecl) bool {
	says := func(text string) bool { return survives.MatchString(text) || harmless.MatchString(text) }
	return says(strings.ReplaceAll(spaced(fn.Name.Name), "_", " ")) || says(fn.Doc.Text()) ||
		slices.ContainsFunc(s.ast.Comments, func(g *ast.CommentGroup) bool {
			return g.Pos() > fn.Pos() && g.End() < fn.End() && says(g.Text())
		}) ||
		contains(fn.Body, func(n ast.Node) bool {
			text, ok := n.(*ast.BasicLit)
			return ok && text.Kind == token.STRING && survives.MatchString(text.Value)
		})
}

// notThere finds names of tests about something that is not there.
var notThere = regexp.MustCompile(`(?i)\b(non|not|doesnt) ?exist|\bnon ?existent\b|\b(unknown|missing|inactive|null|without|before|uninitiali[sz]ed|unset|unregistered|no)\b`)

// meetsNothing: the last thing that the test does is to call a function of the project that returns
// nothing, with a nil or when its name says that something is not there. The guard in that function
// is what it looks for, and without it the test panics.
func (b *builder) meetsNothing(fn *ast.FuncDecl) bool {
	var last *ast.CallExpr
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		stmt, ok := n.(*ast.ExprStmt)
		if !ok {
			return true
		}
		if call, ok := ast.Unparen(stmt.X).(*ast.CallExpr); ok {
			if callee := b.callee(call); callee != nil && callee.Pkg() != nil && b.Own(callee.Pkg()) {
				last = call
			}
		}
		return true
	})
	if last == nil || b.callee(last).Signature().Results().Len() > 0 {
		return false
	}
	return notThere.MatchString(strings.ReplaceAll(spaced(fn.Name.Name), "_", " ")) ||
		slices.ContainsFunc(last.Args, func(x ast.Expr) bool { return b.Info.Types[x].IsNil() })
}

// sleeps tells whether a block calls time.Sleep.
func (b *builder) sleeps(body *ast.BlockStmt) bool {
	return contains(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return false
		}
		callee := b.callee(call)
		return callee != nil && callee.FullName() == "time.Sleep"
	})
}

// skips tells whether one of the statements is `t.Skip("...")`.
func (b *builder) skips(list []ast.Stmt) bool {
	return slices.ContainsFunc(list, func(stmt ast.Stmt) bool {
		x, ok := stmt.(*ast.ExprStmt)
		if !ok {
			return false
		}
		call, ok := x.X.(*ast.CallExpr)
		if !ok {
			return false
		}
		fn := b.callee(call)
		return fn != nil && strings.HasPrefix(fn.FullName(), "(*testing.common).Skip")
	})
}

// spaced puts a space before each capital letter that starts a word, so that a pattern finds
// words in the name of a function.
func spaced(name string) string {
	return acronym.ReplaceAllString(capital.ReplaceAllString(name, "$1 $2"), "$1 $2")
}

var (
	capital = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	acronym = regexp.MustCompile(`([A-Z])([A-Z][a-z])`)
)

// isTestHandle tells whether a value can make a test fail: *testing.T, or an interface that
// stands for it.
func isTestHandle(t types.Type) bool {
	if n := namedOf(t); n != nil && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "testing" {
		return true
	}
	it, ok := t.Underlying().(*types.Interface)
	if !ok {
		return false
	}
	for m := range it.Methods() {
		if sig := m.Signature(); facts.Failing[m.Name()] && sig.Results().Len() == 0 {
			return true
		}
	}
	return false
}

// handsTest tells whether a call passes on something that can make the test fail.
func handsTest(c *ssa.CallCommon) bool {
	for _, arg := range c.Args {
		if mk, ok := arg.(*ssa.MakeInterface); ok {
			arg = mk.X
		}
		if isTestHandle(arg.Type()) {
			return true
		}
	}
	return c.IsInvoke() && isTestHandle(c.Value.Type())
}

// givesUp tells whether the code of f, without the literals in it, panics on purpose, or skips the
// test before anything else is decided.
func givesUp(f *ssa.Function) bool {
	for i, b := range f.Blocks {
		if p, ok := b.Instrs[len(b.Instrs)-1].(*ssa.Panic); ok && p.Pos().IsValid() {
			return true
		}
		if i == 0 && slices.ContainsFunc(b.Instrs, func(instr ssa.Instruction) bool {
			call, ok := instr.(*ssa.Call)
			return ok && strings.HasPrefix(calledName(call.Common()), "(*testing.common).Skip")
		}) {
			return true
		}
	}
	return false
}

// takesHandle tells whether f gets something that can make a test fail, or keeps it in a field.
func takesHandle(f *ssa.Function) bool {
	return slices.ContainsFunc(f.Params, func(v *ssa.Parameter) bool { return isTestHandle(v.Type()) }) ||
		slices.ContainsFunc(f.Blocks, func(b *ssa.BasicBlock) bool {
			return slices.ContainsFunc(b.Instrs, func(instr ssa.Instruction) bool {
				s, ok := instr.(*ssa.Store)
				if !ok {
					return false
				}
				_, field := s.Addr.(*ssa.FieldAddr)
				return field && isTestHandle(s.Val.Type())
			})
		})
}

// endless tells whether no way through the code of f comes to a return.
func endless(f *ssa.Function) bool {
	return len(f.Blocks) > 0 && !slices.ContainsFunc(f.Blocks, func(b *ssa.BasicBlock) bool {
		_, ok := b.Instrs[len(b.Instrs)-1].(*ssa.Return)
		return ok && b != f.Recover
	})
}
