package extract

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// spots writes down the places of a file that only the whole project can judge, see facts.Spot.
func (b *builder) spots(s *source) {
	for _, d := range s.ast.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		from := b.key(b.symbol(b.Info.Defs[fn.Name]))
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				b.contextKey(s, from, call)
			}
			return true
		})
		if s.test || s.generated {
			continue
		}
		b.answersOn(s, from, fn.Type, fn.Body)
		b.locks(s, from, fn)
	}
}

// ours: the project declares the function. Those of the language, such as error.Error, are nobody's.
func (b *builder) ours(fn *types.Func) bool {
	return fn != nil && fn.Pkg() != nil && b.Own(fn.Pkg())
}

func (b *builder) spot(s *source, kind facts.SpotKind, from facts.Key, at ast.Node, call *ast.CallExpr) *facts.Spot {
	p := facts.Spot{Kind: kind, From: from, Pos: b.span(at.Pos(), at.End()), Code: s.code(at.Pos(), at.End()), Func: facts.None}
	if call != nil {
		if fn := b.callee(call); fn != nil {
			fn = fn.Origin()
			p.Callee = fn.FullName()
			if symbol := b.symbol(fn); symbol != "" {
				p.Callee, p.Func = symbol, b.key(symbol)
			}
		}
	}
	b.out.Spots = append(b.out.Spots, p)
	return &b.out.Spots[len(b.out.Spots)-1]
}

// contextKey finds `ctx.Value(key)` and `context.WithValue(ctx, key, v)`, and the same of the
// contexts of web frameworks, whose keys are texts.
func (b *builder) contextKey(s *source, from facts.Key, call *ast.CallExpr) {
	fn := b.callee(call)
	if fn == nil || fn.Pkg() == nil || b.ours(fn) || len(call.Args) == 0 {
		return
	}
	at := 0
	if fn.FullName() == "context.WithValue" {
		at = 1
	} else if sig := fn.Signature(); sig.Recv() == nil || sig.Params().Len() == 0 || !strings.HasSuffix(namedName(sig.Recv().Type()), "ontext") && namedName(sig.Recv().Type()) != "Ctx" {
		return
	}
	if at >= len(call.Args) {
		return
	}
	key, open := b.keyIdentity(call.Args[at])
	if key == "" {
		return
	}
	p := b.spot(s, facts.ContextKey, from, call, call)
	p.Name, p.Open, p.Explained = key, open, s.explained(call, call)
	p.Args = int32(len(call.Args))
}

func namedName(t types.Type) string {
	if n := namedOf(t); n != nil {
		return n.Obj().Name()
	}
	return ""
}

// keyIdentity names the value of a key: its type with the constant, the variable or nothing for a
// struct without fields. An open one is only known by its type.
func (b *builder) keyIdentity(x ast.Expr) (name string, open bool) {
	x = ast.Unparen(x)
	tv := b.Info.Types[x]
	if tv.Type == nil {
		return "", false
	}
	typ := canon(tv.Type)
	if tv.Value != nil {
		return typ + "=" + tv.Value.ExactString(), false
	}
	if u, ok := x.(*ast.UnaryExpr); ok && u.Op == token.AND {
		x = ast.Unparen(u.X)
	}
	switch x := x.(type) {
	case *ast.CompositeLit:
		if st, ok := structOf(tv.Type); ok && st.NumFields() == 0 {
			return typ, false
		}
	case *ast.Ident:
		return b.varIdentity(x, typ)
	case *ast.SelectorExpr:
		return b.varIdentity(x.Sel, typ)
	}
	return typ, true
}

func (b *builder) varIdentity(id *ast.Ident, typ string) (string, bool) {
	if v, ok := b.Info.Uses[id].(*types.Var); ok && v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
		if st, ok := structOf(v.Type()); ok && st.NumFields() == 0 {
			return typ, false // all values of the type are equal
		}
		return typ + "@" + v.Pkg().Path() + "." + v.Name(), false
	}
	return typ, true
}

// answersOn finds handlers that go on after they have answered with an error: `if err != nil {
// http.Error(w, ...) }` without a return, when the code after it answers again.
func (b *builder) answersOn(s *source, from facts.Key, typ *ast.FuncType, body *ast.BlockStmt) {
	writers := map[types.Object]bool{}
	for _, f := range typ.Params.List {
		for _, name := range f.Names {
			if o := b.Info.Defs[name]; o != nil && isAnswerer(o.Type()) {
				writers[o] = true
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		if lit, ok := n.(*ast.FuncLit); ok {
			b.answersOn(s, from, lit.Type, lit.Body)
			return false
		}
		var list []ast.Stmt
		switch n := n.(type) {
		case *ast.BlockStmt:
			list = n.List
		case *ast.CaseClause:
			list = n.Body
		}
		if len(writers) == 0 {
			return true
		}
		for i, stmt := range list {
			branch, ok := stmt.(*ast.IfStmt)
			if !ok || branch.Else != nil || len(branch.Body.List) == 0 || i+1 == len(list) {
				continue
			}
			last, ok := branch.Body.List[len(branch.Body.List)-1].(*ast.ExprStmt)
			if !ok {
				continue
			}
			call, ok := last.X.(*ast.CallExpr)
			if !ok || !b.usesAny(call, writers) {
				continue
			}
			for _, next := range list[i+1:] {
				for _, again := range b.answering(next, writers) {
					fn := b.callee(again)
					if fn == nil {
						continue
					}
					fn = fn.Origin()
					p := b.spot(s, facts.AnswersOn, from, last, call)
					p.Name = b.status(call)
					p.Explained = s.explained(last, last)
					p.Value = fn.FullName()
					if symbol := b.symbol(fn); symbol != "" {
						p.Value, p.Next = symbol, b.key(symbol)+1
					}
				}
			}
		}
		return true
	})
}

// isAnswerer: whoever has a value of the type can answer a request.
func isAnswerer(t types.Type) bool {
	return isNamed(t, "net/http", "ResponseWriter") || isNamed(t, "github.com/gin-gonic/gin", "Context")
}

func (b *builder) usesAny(n ast.Node, vars map[types.Object]bool) bool {
	return contains(n, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		return ok && vars[b.Info.Uses[id]]
	})
}

// answering lists the calls in a statement that get the writer.
func (b *builder) answering(stmt ast.Stmt, writers map[types.Object]bool) (calls []*ast.CallExpr) {
	ast.Inspect(stmt, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok && b.usesAny(call, writers) {
			calls = append(calls, call)
			return false
		}
		return true
	})
	return calls
}

// status gives the first constant among the arguments that is an HTTP status of a failure.
func (b *builder) status(call *ast.CallExpr) string {
	for _, arg := range call.Args {
		if v := b.Info.Types[arg].Value; v != nil && v.Kind() == constant.Int {
			if n, ok := constant.Int64Val(v); ok && n >= 400 && n < 600 {
				return v.ExactString()
			}
		}
	}
	return ""
}
