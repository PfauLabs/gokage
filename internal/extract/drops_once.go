package extract

import (
	"go/ast"
	"go/types"
	"regexp"

	"github.com/PfauLabs/gokage/internal/facts"
)

// closing: a second call of Close has nothing left to do, and nil is the right answer.
var closing = regexp.MustCompile(`(?i)close|stop|shutdown|cleanup|teardown|cancel|dispose|release|destroy|finali[sz]e|finish|flush`)

// passing: such a call leaves nothing behind that a later caller could miss.
var passing = regexp.MustCompile(`(?i)^(wait|print|write|log|report|warn|notify)`)

// once finds `o.Do(func() { err = f() })` in a function that returns err, its own variable: the
// first caller gets the error, and every later one gets nil.
func (b *builder) once(s *source, from facts.Key, fn *ast.FuncDecl, stmt *ast.ExprStmt, body *ast.BlockStmt, results *types.Tuple) {
	call, ok := stmt.X.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 || closing.MatchString(fn.Name.Name) {
		return
	}
	lit, isLit := call.Args[0].(*ast.FuncLit)
	do := b.callee(call)
	if !isLit || do == nil || do.FullName() != "(*sync.Once).Do" {
		return
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	if id := rootOf(sel.X); id == nil || !packageLevel(b.Info.Uses[id]) && body.Pos() <= b.Info.Uses[id].Pos() && b.Info.Uses[id].Pos() < body.End() {
		return // the variable, or the value that it is in, is as old as the call
	}
	var lost *types.Var
	kept, sets := false, false
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		a, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for i, left := range a.Lhs {
			t := b.Info.TypeOf(left)
			if t == nil {
				continue
			}
			if !types.Identical(t, errorType) {
				// Later callers go on with what the closure has set up, or has not.
				root := rootOf(left)
				basic, isBasic := t.Underlying().(*types.Basic)
				sets = sets || root != nil && !(isBasic && basic.Kind() == types.Bool) &&
					(packageLevel(b.Info.ObjectOf(root)) || ast.Expr(root) != left && b.Info.ObjectOf(root).Pos() < lit.Pos())
				continue
			}
			id, isIdent := left.(*ast.Ident)
			if !isIdent || packageLevel(b.Info.ObjectOf(id)) {
				kept = kept || !b.Info.Types[a.Rhs[min(i, len(a.Rhs)-1)]].IsNil()
				continue
			}
			v, ok := b.Info.Uses[id].(*types.Var)
			if !ok || lit.Pos() <= v.Pos() && v.Pos() < lit.End() {
				continue
			}
			if v.Pos() < body.Pos() && !isResult(results, v) {
				kept = true // a literal around this one has it
				continue
			}
			if call, ok := ast.Unparen(a.Rhs[min(i, len(a.Rhs)-1)]).(*ast.CallExpr); ok {
				if f := b.callee(call); f != nil && b.Own(f.Pkg()) && !passing.MatchString(f.Name()) {
					sets = true // what it sets up is in the project
				}
			}
			lost = v
		}
		return true
	})
	if lost == nil || kept || !sets || !b.returnsLater(body, stmt, lost, isResult(results, lost)) {
		return
	}
	b.out.Drops = append(b.out.Drops, facts.Drop{Kind: facts.Once, From: from, Pos: b.span(call.Fun.Pos(), call.Fun.End()), Code: s.code(call.Fun.Pos(), call.Fun.End()),
		Func: facts.None, NilUsed: lost.Name(), Explained: s.excused(stmt, stmt)})
}

// rootOf gives x in `x.a.b[0]`.
func rootOf(e ast.Expr) *ast.Ident {
	for {
		switch at := ast.Unparen(e).(type) {
		case *ast.Ident:
			return at
		case *ast.SelectorExpr:
			e = at.X
		case *ast.IndexExpr:
			e = at.X
		case *ast.StarExpr:
			e = at.X
		default:
			return nil
		}
	}
}

func isResult(results *types.Tuple, v *types.Var) bool {
	for r := range results.Variables() {
		if r == v {
			return true
		}
	}
	return false
}

// returnsLater tells whether a return after the statement gives the variable away.
func (b *builder) returnsLater(body *ast.BlockStmt, stmt ast.Stmt, v *types.Var, isResult bool) bool {
	return contains(body, func(n ast.Node) bool {
		ret, ok := n.(*ast.ReturnStmt)
		return ok && ret.Pos() > stmt.End() && (isResult && len(ret.Results) == 0 || b.uses(ret, v))
	})
}
