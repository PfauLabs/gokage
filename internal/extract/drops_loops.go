package extract

import (
	"go/ast"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// unasked finds loops such as `for rows.Next()` over a value that also has an Err method, in
// functions that never call it. A loop that a failure has ended looks like one that is done.
func (b *builder) unasked(s *source, from facts.Key, fn *ast.FuncDecl, loop *ast.ForStmt, searches bool) {
	call := b.nextCall(loop.Cond)
	if call == nil {
		return
	}
	sel := call.Fun.(*ast.SelectorExpr)
	id := sel.X.(*ast.Ident)
	o, _ := b.Info.Uses[id].(*types.Var)
	made := b.madeBy(fn, o)
	if made == nil || b.onMemory(fn, made) || b.inTransaction(made) {
		return
	}
	inside := false
	if b.mayAsk(fn, o, "Err", nil) {
		if inside = !b.mayAsk(fn, o, "Err", loop.Body); !inside {
			return
		}
	}
	b.neverAsked(o, "Err", facts.Drop{Kind: facts.Unasked, From: from, Pos: b.span(loop.Cond.Pos(), loop.Cond.End()),
		Code:      "for " + s.code(loop.Cond.Pos(), loop.Cond.End()),
		Explained: s.explained(loop.Cond, loop.Cond) || s.namesErr(loop, id.Name), NilUsed: id.Name, Inside: inside,
		Searches: searches, Told: b.told(fn, o, made), Closed: b.closeChecked(fn, o)})
}

// inTransaction: `tx.Query()`, by the type or the name of tx. What ends the loop ends the transaction
// too, so that the next call or the commit fails and says so.
func (b *builder) inTransaction(made *ast.CallExpr) bool {
	sel, ok := made.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	if name := argName(sel.X); name == "tx" || name == "Tx" || name == "txn" {
		return true
	}
	t := b.Info.TypeOf(sel.X)
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	return ok && named.Obj().Name() == "Tx"
}

// closeChecked tells whether the function looks at the error of x.Close().
func (b *builder) closeChecked(fn *ast.FuncDecl, x *types.Var) bool {
	closes := func(e ast.Expr) bool {
		call, ok := ast.Unparen(e).(*ast.CallExpr)
		if !ok {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		return ok && sel.Sel.Name == "Close" && b.isVar(sel.X, x)
	}
	return contains(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			last, ok := n.Lhs[len(n.Lhs)-1].(*ast.Ident)
			return len(n.Rhs) == 1 && closes(n.Rhs[0]) && !(ok && last.Name == "_")
		case *ast.ReturnStmt:
			return slices.ContainsFunc(n.Results, closes)
		}
		return false
	})
}

// neverAsked writes a drop down if the variable has a method that would have given the error.
func (b *builder) neverAsked(o *types.Var, method string, d facts.Drop) {
	m, _, _ := types.LookupFieldOrMethod(o.Type(), true, o.Pkg(), method)
	err, ok := m.(*types.Func)
	if !ok || err.Signature().Params().Len() != 0 || !returnsError(err.Signature().Results()) {
		return
	}
	err = err.Origin()
	d.Callee, d.Func = err.FullName(), facts.None
	if symbol := b.symbol(err); symbol != "" {
		d.Callee, d.Func = symbol, b.key(symbol)
	}
	b.out.Drops = append(b.out.Drops, d)
}

// unflushed finds `w.Flush()` without a result, as csv.Writer has it, in functions that never
// call w.Error. What the disk or the connection refuses is lost there.
func (b *builder) unflushed(s *source, from facts.Key, fn *ast.FuncDecl, at ast.Stmt, x ast.Expr) {
	call, ok := ast.Unparen(x).(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Flush" {
		return
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return
	}
	o, _ := b.Info.Uses[id].(*types.Var)
	made := b.madeBy(fn, o)
	if made == nil || b.mayAsk(fn, o, "Error", nil) || b.cannotLose(fn, made) {
		return
	}
	b.neverAsked(o, "Error", facts.Drop{Kind: facts.Unflushed, From: from, Pos: b.span(at.Pos(), at.End()),
		Code: s.code(at.Pos(), at.End()), Explained: s.explained(at, at), NilUsed: id.Name})
}

// cannotLose tells whether nothing that lasts is lost with the errors of a writer: it writes to
// memory, to a terminal or to a client.
func (b *builder) cannotLose(fn *ast.FuncDecl, made *ast.CallExpr) bool {
	return b.onMemory(fn, made) || slices.ContainsFunc(made.Args, func(arg ast.Expr) bool {
		if isNamed(b.Info.TypeOf(arg), "net/http", "ResponseWriter") {
			return true
		}
		switch x := ast.Unparen(arg).(type) {
		case *ast.SelectorExpr: // os.Stdout, streams.Out
			return output.MatchString(x.Sel.Name)
		case *ast.CallExpr: // as cobra has it with OutOrStdout
			name := calleeName(x)
			return name != nil && strings.Contains(name.Name, "Std")
		}
		return false
	})
}

var output = regexp.MustCompile(`(?i)^((std)?(out|err)|errout)$`)

// failsAfter: whatever happens after a loop, the function returns an error, so that nobody takes the
// loop for complete.
func (b *builder) failsAfter(stack []ast.Node, loop *ast.ForStmt) bool {
	list := listAround(stack)
	i := slices.Index(list, ast.Stmt(loop))
	if i < 0 || i+1 == len(list) {
		return false
	}
	rest := list[i+1:]
	last, ok := rest[len(rest)-1].(*ast.ReturnStmt)
	return ok && b.returnsFailure(last) && !slices.ContainsFunc(rest, func(stmt ast.Stmt) bool {
		return contains(stmt, func(n ast.Node) bool {
			ret, ok := n.(*ast.ReturnStmt)
			return ok && !b.returnsFailure(ret)
		})
	})
}

// namesErr: a comment in or below a loop says why nobody asks, as in "r.Err() is expected here".
func (s *source) namesErr(loop *ast.ForStmt, name string) bool {
	return slices.ContainsFunc(s.ast.Comments, func(g *ast.CommentGroup) bool {
		line := s.line(g.Pos())
		return line >= s.line(loop.Pos()) && line <= s.line(loop.End())+1 && strings.Contains(g.Text(), name+".Err")
	})
}

// nextCall gives the `x.Next()` that a loop runs on. A loop on `x.Next() == kind` ends for other
// reasons as well, and one on `x.Next() && n < 10` wants only a part.
func (b *builder) nextCall(cond ast.Expr) *ast.CallExpr {
	call, ok := ast.Unparen(cond).(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return nil
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || b.Info.Selections[sel] == nil {
		return nil
	}
	if _, ok := sel.X.(*ast.Ident); !ok {
		return nil
	}
	return call
}

// madeBy gives the call that a local variable gets its value from.
func (b *builder) madeBy(fn *ast.FuncDecl, o *types.Var) *ast.CallExpr {
	if o == nil {
		return nil
	}
	var made *ast.CallExpr
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if a, ok := n.(*ast.AssignStmt); ok && len(a.Rhs) == 1 {
			for _, left := range a.Lhs {
				if id, ok := left.(*ast.Ident); ok && b.Info.ObjectOf(id) == o {
					made, _ = ast.Unparen(a.Rhs[0]).(*ast.CallExpr)
				}
			}
		}
		return true
	})
	return made
}

func (b *builder) madeAt(fn *ast.FuncDecl, x ast.Expr) *ast.CallExpr {
	id, ok := ast.Unparen(x).(*ast.Ident)
	if !ok {
		return nil
	}
	v, _ := b.Info.Uses[id].(*types.Var)
	return b.madeBy(fn, v)
}

// mayAsk tells whether the function asks a value for its error, or gives it to somebody who may.
// What stands in the part except does not count.
func (b *builder) mayAsk(fn *ast.FuncDecl, o types.Object, method string, except *ast.BlockStmt) bool {
	known := map[*ast.Ident]bool{} // the uses that do neither
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if n == except && except != nil {
			return false
		}
		switch n := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := n.X.(*ast.Ident); ok && b.Info.Uses[id] == o {
				known[id] = true
				found = found || n.Sel.Name == method
			}
		case *ast.AssignStmt:
			for _, left := range n.Lhs {
				if id, ok := left.(*ast.Ident); ok {
					known[id] = true
				}
			}
		case *ast.Ident:
			found = found || b.Info.Uses[n] == o && !known[n]
		}
		return !found
	})
	return found
}

// onMemory: a reader or writer that is made from a string or a buffer does not fail. A
// bufio.Writer keeps the error for whoever flushes it. One may stand on another, as a gzip.Writer
// on a base64 encoder.
func (b *builder) onMemory(fn *ast.FuncDecl, made *ast.CallExpr) bool {
	inMemory := func(x ast.Expr) bool {
		t := b.Info.TypeOf(x)
		return isNamed(t, "strings", "Reader") || isNamed(t, "bytes", "Reader") || isNamed(t, "bytes", "Buffer") ||
			isNamed(t, "strings", "Builder") || isNamed(t, "bufio", "Writer")
	}
	return slices.ContainsFunc(made.Args, func(arg ast.Expr) bool {
		if inMemory(arg) {
			return true
		}
		if below := b.madeAt(fn, arg); below != nil && below.End() < made.Pos() && b.onMemory(fn, below) {
			return true
		}
		id, ok := ast.Unparen(arg).(*ast.Ident)
		if !ok || b.Info.TypeOf(arg) == nil || !types.IsInterface(b.Info.TypeOf(arg)) {
			return false
		}
		held := false // `var w io.Writer = buf`
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if v, ok := n.(*ast.ValueSpec); ok && len(v.Names) == 1 && len(v.Values) == 1 && b.Info.Defs[v.Names[0]] == b.Info.Uses[id] {
				held = held || inMemory(v.Values[0])
			}
			return !held
		})
		return held
	})
}
