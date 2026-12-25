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
			t.Survives = b.saysSurvives(s, fn)
		}
		t.Idle = true
		skips := false
		for _, stmt := range fn.Body.List {
			if call, ok := stmt.(*ast.ExprStmt); ok {
				skips = skips || b.isSkip(call.X)
			}
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.GoStmt, *ast.SelectStmt:
				t.Waits = true
			case *ast.ValueSpec: // `var _ I = T{}` is for the compiler
				t.Compiles = t.Compiles || n.Names[0].Name == "_"
			case *ast.IfStmt:
				t.ByHand = t.ByHand || b.asksFlag(n)
			case *ast.UnaryExpr:
				t.Waits = t.Waits || n.Op == token.ARROW
			case *ast.CallExpr:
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
		t.Idle = t.Idle || skips
		b.out.Tests = append(b.out.Tests, t)
	}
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
	return ok && packageLevel(b.Info.Uses[id]) && slices.ContainsFunc(branch.Body.List, func(stmt ast.Stmt) bool {
		call, ok := stmt.(*ast.ExprStmt)
		return ok && b.isSkip(call.X)
	})
}

// failsItself tells whether a test calls t.Error, t.Fatal or the like itself.
func (b *builder) failsItself(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && !found {
			sel, ok := call.Fun.(*ast.SelectorExpr)
			found = ok && failing[sel.Sel.Name] && isTestHandle(b.Info.TypeOf(sel.X))
		}
		return !found
	})
	return found
}

// saysSurvives tells whether the name of a test, a comment or a string in it says that it is
// enough to get to the end.
func (b *builder) saysSurvives(s *source, fn *ast.FuncDecl) bool {
	if survives.MatchString(strings.ReplaceAll(spaced(fn.Name.Name), "_", " ")) || survives.MatchString(fn.Doc.Text()) ||
		slices.ContainsFunc(s.ast.Comments, func(g *ast.CommentGroup) bool {
			return g.Pos() > fn.Pos() && g.End() < fn.End() && survives.MatchString(g.Text())
		}) {
		return true
	}
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if text, ok := n.(*ast.BasicLit); ok && text.Kind == token.STRING {
			found = found || survives.MatchString(text.Value)
		}
		return !found
	})
	return found
}

// isSkip: `t.Skip("...")`.
func (b *builder) isSkip(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := b.callee(call)
	return fn != nil && strings.HasPrefix(fn.FullName(), "(*testing.common).Skip")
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

// failing are the methods that a test fails with.
var failing = map[string]bool{"Error": true, "Errorf": true, "Fatal": true, "Fatalf": true, "Fail": true, "FailNow": true}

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
		if sig := m.Signature(); failing[m.Name()] && sig.Results().Len() == 0 {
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
