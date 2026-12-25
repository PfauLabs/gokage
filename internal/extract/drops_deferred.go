package extract

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/PfauLabs/gokage/internal/facts"
)

// deferred finds `defer func() { err = f.Close() }()` where err is a variable of the function and
// not its result. The function has given its results away by then, and nobody reads the variable.
func (b *builder) deferred(s *source, from facts.Key, stmt *ast.DeferStmt, body *ast.BlockStmt, results *types.Tuple) {
	lit, ok := ast.Unparen(stmt.Call.Fun).(*ast.FuncLit)
	if !ok {
		return
	}
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		a, ok := n.(*ast.AssignStmt)
		if !ok || a.Tok != token.ASSIGN || len(a.Rhs) != 1 || b.Info.Types[a.Rhs[0]].IsNil() {
			return true
		}
		id, ok := a.Lhs[len(a.Lhs)-1].(*ast.Ident)
		if !ok {
			return true
		}
		v, ok := b.Info.Uses[id].(*types.Var)
		if !ok || !types.Identical(v.Type(), errorType) || v.Pos() < body.Pos() || v.Pos() > stmt.Pos() || b.readElsewhere(body, lit, a, v) {
			return true
		}
		d := facts.Drop{Kind: facts.Deferred, From: from, Pos: b.span(a.Pos(), a.End()), Code: s.code(a.Pos(), a.End()),
			Func: facts.None, Explained: s.explained(a, a), NilUsed: v.Name()}
		for r := range results.Variables() {
			d.Shadowed = d.Shadowed || r.Name() == v.Name()
		}
		b.out.Drops = append(b.out.Drops, d)
		return true
	})
}

// readElsewhere tells whether code may read v after the assignment: the rest of the deferred
// literal, or another literal of the function, which may run later.
func (b *builder) readElsewhere(body *ast.BlockStmt, lit *ast.FuncLit, a *ast.AssignStmt, v *types.Var) bool {
	return contains(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return n != lit && !(n.Pos() < lit.Pos() && lit.End() <= n.End()) && b.uses(n, v)
		case *ast.UnaryExpr: // somebody may keep the address
			return n.Op == token.AND && b.isVar(n.X, v)
		case *ast.Ident:
			return b.Info.Uses[n] == v && n.Pos() >= a.End() && n.End() <= lit.End()
		}
		return false
	})
}

// early finds `defer done(err)` when err gets a value only later: the arguments of a deferred
// call are read where it stands, and not when it runs.
func (b *builder) early(s *source, from facts.Key, stmt *ast.DeferStmt, body *ast.BlockStmt, results *types.Tuple) {
	for _, arg := range stmt.Call.Args {
		id, ok := ast.Unparen(arg).(*ast.Ident)
		if !ok {
			continue
		}
		v, ok := b.Info.Uses[id].(*types.Var)
		if !ok || !types.Identical(v.Type(), errorType) {
			continue
		}
		isResult := false
		for r := range results.Variables() {
			isResult = isResult || r == v
		}
		later := false
		ast.Inspect(body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.AssignStmt:
				for _, left := range n.Lhs {
					later = later || n.Pos() > stmt.End() && b.isVar(left, v)
				}
			case *ast.ReturnStmt:
				later = later || isResult && n.Pos() > stmt.End() && len(n.Results) > 0 && !b.Info.Types[n.Results[len(n.Results)-1]].IsNil()
			}
			return !later
		})
		if later {
			b.drop(s, facts.Early, from, stmt, stmt, stmt.Call)
			b.out.Drops[len(b.out.Drops)-1].NilUsed = v.Name()
		}
	}
}
