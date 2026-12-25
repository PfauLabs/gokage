package extract

import (
	"go/ast"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// forwards writes down the functions of a file that only pass their parameters on.
func (b *builder) forwards(s *source) {
	wrappers := aboveGroup(s.ast)
	for _, d := range s.ast.Decls {
		d, ok := d.(*ast.FuncDecl)
		if !ok || d.Body == nil || len(d.Body.List) != 1 {
			continue
		}
		fn, _ := b.Info.Defs[d.Name].(*types.Func)
		symbol := b.symbol(fn)
		call := onlyCall(d.Body.List[0])
		if symbol == "" || call == nil {
			continue
		}
		callee := b.callee(call)
		if callee == nil || !b.passesOn(fn, callee, call) {
			continue
		}
		f := facts.Forward{Func: b.key(symbol), Callee: callee.Origin().FullName(), Target: facts.None}
		if to := b.symbol(callee); to != "" {
			f.Callee, f.Target = to, b.key(to)
		}
		f.Named = wrappers || d.Doc != nil && namesCallee(d.Doc, fn, callee)
		b.out.Forwards = append(b.out.Forwards, f)
	}
}

// onlyCall is the call that a statement consists of, or returns.
func onlyCall(stmt ast.Stmt) *ast.CallExpr {
	var e ast.Expr
	switch stmt := stmt.(type) {
	case *ast.ExprStmt:
		e = stmt.X
	case *ast.ReturnStmt:
		if len(stmt.Results) == 1 {
			e = stmt.Results[0]
		}
	}
	call, _ := ast.Unparen(e).(*ast.CallExpr)
	return call
}

// passesOn tells whether the arguments are the parameters of fn, all of them and in order, and
// both functions have the same parameter and result types. A callee with a receiver counts
// only if fn has the same one: `s.store.Get(id)` leads the caller somewhere else.
func (b *builder) passesOn(fn, callee *types.Func, call *ast.CallExpr) bool {
	sig, called := fn.Signature(), callee.Signature()
	if called.Recv() != nil {
		sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if !ok || sig.Recv() == nil {
			return false
		}
		if id, ok := ast.Unparen(sel.X).(*ast.Ident); !ok || b.Info.Uses[id] != sig.Recv() {
			return false
		}
	}
	if sig.TypeParams().Len() > 0 || called.TypeParams().Len() > 0 || len(call.Args) != sig.Params().Len() || sig.Variadic() != call.Ellipsis.IsValid() ||
		!types.Identical(sig.Params(), called.Params()) || !types.Identical(sig.Results(), called.Results()) || sig.Variadic() != called.Variadic() {
		return false
	}
	for i, arg := range call.Args {
		if id, ok := ast.Unparen(arg).(*ast.Ident); !ok || b.Info.Uses[id] != sig.Params().At(i) {
			return false
		}
	}
	return true
}

var delegates = regexp.MustCompile(`(?i)\b(delegate|wrap|facade|alias|shorthand|convenience|forward|pass-?through|exported (form|version))`)

// aboveGroup tells whether a comment that belongs to no declaration says that the functions
// around it are wrappers.
func aboveGroup(f *ast.File) bool {
	for _, g := range f.Comments {
		if g.Pos() > f.Name.End() && delegates.MatchString(g.Text()) && !slices.ContainsFunc(f.Decls, func(d ast.Decl) bool {
			start := d.Pos()
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Doc != nil {
					start = d.Doc.Pos()
				}
			case *ast.GenDecl:
				if d.Doc != nil {
					start = d.Doc.Pos()
				}
			}
			return start <= g.Pos() && g.Pos() < d.End()
		}) {
			return true
		}
	}
	return false
}

// namesCallee tells whether a comment shows that its author knows both functions.
func namesCallee(comment *ast.CommentGroup, fn, callee *types.Func) bool {
	doc := wholeText(comment)
	name := callee.Name()
	if name == fn.Name() || strings.ToLower(name) == name { // "Size is the size" names nothing
		name = callee.Pkg().Name() + "." + name
	}
	return delegates.MatchString(doc) || regexp.MustCompile(`\b`+regexp.QuoteMeta(name)+`\b`).MatchString(doc)
}
