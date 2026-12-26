package extract

import (
	"go/ast"
	"go/constant"
	"go/types"

	"github.com/PfauLabs/gokage/internal/facts"
)

// answersOn finds handlers that go on after a branch in which they have answered: `if err != nil {
// http.Error(w, ...) }` without a return, when the code after it answers again.
func (b *builder) answersOn(s *source) {
	for _, d := range s.ast.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
			b.handler(s, b.key(b.symbol(b.Info.Defs[fn.Name])), fn.Type, fn.Body)
		}
	}
}

// handler looks at one function, and at the literals in it for themselves.
func (b *builder) handler(s *source, from facts.Key, typ *ast.FuncType, body *ast.BlockStmt) {
	writers := map[types.Object]bool{}
	for _, f := range typ.Params.List {
		for _, name := range f.Names {
			if o := b.Info.Defs[name]; o != nil && isWriter(o.Type()) {
				writers[o] = true
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			b.handler(s, from, n.Type, n.Body)
			return false
		case *ast.BlockStmt:
			if len(writers) > 0 {
				b.answersTwice(s, from, n.List, writers)
			}
		case *ast.CaseClause:
			if len(writers) > 0 {
				b.answersTwice(s, from, n.Body, writers)
			}
		}
		return true
	})
}

// isWriter: whoever has a value of the type can answer a request.
func isWriter(t types.Type) bool {
	return isNamed(t, "net/http", "ResponseWriter") || isNamed(t, "github.com/gin-gonic/gin", "Context")
}

func (b *builder) answersTwice(s *source, from facts.Key, list []ast.Stmt, writers map[types.Object]bool) {
	for i, stmt := range list {
		branch, ok := stmt.(*ast.IfStmt)
		if !ok || branch.Else != nil || len(branch.Body.List) == 0 {
			continue
		}
		last, ok := branch.Body.List[len(branch.Body.List)-1].(*ast.ExprStmt)
		if !ok {
			continue
		}
		first, ok := last.X.(*ast.CallExpr)
		if !ok || !b.gets(first, writers) {
			continue
		}
		called, ok := b.calledBy(first)
		if !ok {
			continue
		}
		for _, next := range list[i+1:] {
			ast.Inspect(next, func(n ast.Node) bool {
				if _, ok := n.(*ast.FuncLit); ok {
					return false
				}
				call, ok := n.(*ast.CallExpr)
				if !ok || !b.gets(call, writers) {
					return true
				}
				if second, ok := b.calledBy(call); ok {
					b.out.Answers = append(b.out.Answers, facts.Answer{From: from, Pos: b.span(last.Pos(), last.End()), Code: s.code(last.Pos(), last.End()),
						First: called, Second: second, Failure: b.failsWith(first), Explained: s.explained(last, last)})
				}
				return false
			})
		}
	}
}

// gets tells whether a call mentions one of the variables.
func (b *builder) gets(call *ast.CallExpr, vars map[types.Object]bool) bool {
	return contains(call, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		return ok && vars[b.Info.Uses[id]]
	})
}

func (b *builder) calledBy(call *ast.CallExpr) (facts.CalledBy, bool) {
	fn := b.callee(call)
	if fn == nil {
		return facts.CalledBy{}, false
	}
	fn = fn.Origin()
	return facts.CalledBy{Name: fn.FullName(), Func: b.key(b.symbol(fn))}, true
}

// failsWith tells whether an argument is the HTTP status of a failure.
func (b *builder) failsWith(call *ast.CallExpr) bool {
	for _, arg := range call.Args {
		if v := b.Info.Types[arg].Value; v != nil && v.Kind() == constant.Int {
			if n, ok := constant.Int64Val(v); ok && n >= 400 && n < 600 {
				return true
			}
		}
	}
	return false
}
