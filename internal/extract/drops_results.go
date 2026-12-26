package extract

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/PfauLabs/gokage/internal/facts"
)

// unread finds `db.Delete(&user)` for a library whose calls give a value that holds the error, as
// gorm.DB does in its field Error. As a statement, nobody can read it.
func (b *builder) unread(s *source, from facts.Key, fn *ast.FuncDecl, at ast.Stmt, x ast.Expr) {
	call, ok := ast.Unparen(x).(*ast.CallExpr)
	if !ok {
		return
	}
	callee := b.callee(call)
	if callee == nil || callee.Pkg() == nil || b.Own(callee.Pkg()) || callee.Signature().Results().Len() != 1 {
		return
	}
	st, ok := structOf(callee.Signature().Results().At(0).Type())
	if !ok {
		return
	}
	for f := range st.Fields() {
		if f.Name() == "Error" && types.Identical(f.Type(), errorType) {
			b.drop(s, facts.Unread, from, at, at, call)
			d := &b.out.Drops[len(b.out.Drops)-1]
			d.Explained = s.excused(at, at)
			d.Tested = slices.ContainsFunc(call.Args, func(arg ast.Expr) bool {
				u, ok := arg.(*ast.UnaryExpr)
				if !ok || u.Op != token.AND {
					return false
				}
				id, ok := u.X.(*ast.Ident)
				return ok && b.tested(fn, b.Info.ObjectOf(id), at.End())
			})
			return
		}
	}
}

var undo = []string{"Rollback", "Close", "Abort", "Cancel", "Discard"}

// replaced finds `if err != nil { return tx.Rollback() }`: the caller learns whether the rollback
// has worked, and not that the work before it has failed.
func (b *builder) replaced(s *source, from facts.Key, branch *ast.IfStmt) {
	err := b.comparedToNil(branch.Cond)
	if err == nil || len(branch.Body.List) == 0 || b.uses(branch.Body, err) {
		return
	}
	ret, ok := branch.Body.List[len(branch.Body.List)-1].(*ast.ReturnStmt)
	if !ok || len(ret.Results) == 0 {
		return
	}
	call, ok := ast.Unparen(ret.Results[len(ret.Results)-1]).(*ast.CallExpr)
	if !ok {
		return
	}
	if fn := b.callee(call); fn != nil && slices.Contains(undo, fn.Name()) && returnsError(fn.Signature().Results()) {
		b.drop(s, facts.Replaced, from, ret, ret, call)
		d := &b.out.Drops[len(b.out.Drops)-1]
		d.NilUsed, d.Explained = err.Name(), s.excused(ret, ret)
	}
}

// stale finds `if status != ok { return err }` when err is nil there: the code has left with every
// other value of it. `return found, err` beside a value mostly means that all is well.
func (b *builder) stale(s *source, from facts.Key, list []ast.Stmt) {
	var clean types.Object // is nil from here on
	for _, stmt := range list {
		branch, ok := stmt.(*ast.IfStmt)
		if !ok {
			if clean != nil && b.changes(stmt, clean) {
				clean = nil
			}
			continue
		}
		if branch.Else == nil && len(branch.Body.List) > 0 {
			if err := b.comparedToNil(branch.Cond); err != nil && ends(branch.Body) {
				clean = err
				continue
			}
		}
		if clean == nil || branch.Init != nil && b.changes(branch.Init, clean) || b.uses(branch.Cond, clean) {
			clean = nil
			continue
		}
		if n := len(branch.Body.List); n > 0 && !b.changes(branch.Body, clean) {
			if ret, ok := branch.Body.List[n-1].(*ast.ReturnStmt); ok && len(ret.Results) > 0 && b.isVar(ret.Results[len(ret.Results)-1], clean) &&
				b.allZero(ret.Results[:len(ret.Results)-1]) {
				b.out.Drops = append(b.out.Drops, facts.Drop{Kind: facts.Stale, From: from, Pos: b.span(ret.Pos(), ret.End()), Code: s.code(branch.Cond.Pos(), branch.Cond.End()),
					Func: facts.None, NilUsed: clean.Name(), Explained: s.excused(ret, ret) || s.excused(branch, branch.Cond)})
			}
		}
		if b.changes(branch, clean) {
			clean = nil
		}
	}
}

// ends tells whether a block leaves the function or the loop.
func ends(body *ast.BlockStmt) bool {
	switch last := body.List[len(body.List)-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BranchStmt:
		return last.Tok == token.CONTINUE || last.Tok == token.BREAK
	}
	return false
}

// allZero tells whether all values are nil or zero.
func (b *builder) allZero(list []ast.Expr) bool {
	return !slices.ContainsFunc(list, func(x ast.Expr) bool {
		tv := b.Info.Types[x]
		return !tv.IsNil() && (tv.Value == nil || !isZero(tv.Value))
	})
}

// changes tells whether code assigns to a variable or gives its address away.
func (b *builder) changes(n ast.Node, v types.Object) bool {
	return contains(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			return slices.ContainsFunc(n.Lhs, func(x ast.Expr) bool { return b.isVar(x, v) })
		case *ast.UnaryExpr:
			return n.Op == token.AND && b.isVar(n.X, v)
		}
		return false
	})
}
