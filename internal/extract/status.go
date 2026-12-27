package extract

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"

	"github.com/PfauLabs/gokage/internal/facts"
)

// tellsFailure finds fields in which an API says itself that something went wrong.
var tellsFailure = regexp.MustCompile(`(?i)err|code|message|msg|status|success|^ok$|fail|fault|detail|reason|result`)

// responses finds HTTP responses whose body the code takes for the answer without a look at the
// status: it saves it to a file, or decodes it and returns what comes out.
func (b *builder) responses(s *source, from facts.Key, fn *ast.FuncDecl) {
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		a, ok := n.(*ast.AssignStmt)
		if !ok || len(a.Rhs) != 1 {
			return true
		}
		call, ok := ast.Unparen(a.Rhs[0]).(*ast.CallExpr)
		if !ok {
			return true
		}
		callee := b.callee(call)
		if callee == nil {
			return true
		}
		for _, left := range a.Lhs {
			id, ok := left.(*ast.Ident)
			if !ok {
				continue
			}
			if v, ok := b.Info.ObjectOf(id).(*types.Var); ok && isNamed(v.Type(), "net/http", "Response") {
				if saved, where := b.trusts(fn, v); where != nil {
					b.out.Responses = append(b.out.Responses, facts.Response{From: from, Callee: callee.FullName(), Func: b.key(b.symbol(callee)), Saved: saved, Mute: !returnsError(b.Info.Defs[fn.Name].Type().(*types.Signature).Results()),
						Pos: b.span(call.Pos(), call.End()), Use: b.span(where.Pos(), where.End()), Code: s.code(where.Pos(), where.End()), Explained: s.excused(a, a) || s.explained(where, where)})
				}
			}
		}
		return true
	})
	if contains(fn.Body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		return ok && (sel.Sel.Name == "StatusCode" || sel.Sel.Name == "Status") && isNamed(b.Info.TypeOf(sel.X), "net/http", "Response")
	}) {
		b.out.AsksStatus = append(b.out.AsksStatus, from)
	}
}

// trusts finds the call that uses the body of a response for good. It gives nil if the response
// goes anywhere else, or if the code looks at more of it than the body.
func (b *builder) trusts(fn *ast.FuncDecl, resp *types.Var) (saved bool, where ast.Node) {
	known := map[*ast.Ident]bool{}
	bodies := map[ast.Expr]bool{}
	other := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := ast.Unparen(n.X).(*ast.Ident); ok && b.Info.Uses[id] == resp {
				known[id] = true
				if n.Sel.Name == "Body" {
					bodies[n] = true
				} else {
					other = true
				}
			}
		case *ast.BinaryExpr:
			for _, x := range []ast.Expr{n.X, n.Y} {
				if id, ok := ast.Unparen(x).(*ast.Ident); ok {
					known[id] = true // resp != nil
				}
			}
		case *ast.AssignStmt:
			for _, x := range n.Lhs {
				if id, ok := x.(*ast.Ident); ok {
					known[id] = true
				}
			}
		case *ast.Ident:
			other = other || b.Info.Uses[n] == resp && !known[n]
		}
		return !other
	})
	if other {
		return false, nil
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || where != nil {
			return where == nil
		}
		callee := b.callee(call)
		if callee == nil {
			return true
		}
		switch callee.FullName() {
		case "os.CreateTemp": // whoever reads the file next will notice
			other = true
		case "io.Copy":
			if len(call.Args) == 2 && bodies[ast.Unparen(call.Args[1])] && isNamed(b.Info.TypeOf(call.Args[0]), "os", "File") && !b.isTerminal(call.Args[0]) {
				saved, where = true, call
			}
		case "(*encoding/json.Decoder).Decode", "(*encoding/xml.Decoder).Decode":
			made, ok := ast.Unparen(call.Fun.(*ast.SelectorExpr).X).(*ast.CallExpr)
			if ok && len(made.Args) == 1 && bodies[ast.Unparen(made.Args[0])] && b.givenAway(fn, call, call.Args[0]) {
				where = call
			}
		case "io.ReadAll", "io/ioutil.ReadAll":
			if len(call.Args) == 1 && bodies[ast.Unparen(call.Args[0])] {
				saved, where = b.trustsData(fn, call)
			}
		}
		return where == nil
	})
	if other {
		return false, nil
	}
	return saved, where
}

// trustsData follows `data, err := io.ReadAll(resp.Body)` when data has one use only.
func (b *builder) trustsData(fn *ast.FuncDecl, read *ast.CallExpr) (saved bool, where ast.Node) {
	var data types.Object
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if a, ok := n.(*ast.AssignStmt); ok && len(a.Rhs) == 1 && ast.Unparen(a.Rhs[0]) == read {
			if id, ok := a.Lhs[0].(*ast.Ident); ok {
				data = b.Info.ObjectOf(id)
			}
		}
		return data == nil
	})
	if data == nil {
		return false, nil
	}
	uses := 0
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && b.Info.Uses[id] == data {
			uses++
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee := b.callee(call)
		if callee == nil {
			return true
		}
		switch callee.FullName() {
		case "os.WriteFile", "io/ioutil.WriteFile":
			if b.isVar(call.Args[1], data) {
				saved, where = true, call
			}
		case "encoding/json.Unmarshal", "encoding/xml.Unmarshal":
			if b.isVar(call.Args[0], data) && b.givenAway(fn, call, call.Args[1]) {
				where = call
			}
		}
		return true
	})
	if uses != 1 {
		return false, nil
	}
	return saved, where
}

// givenAway tells whether the function returns what it has decoded without a look at it, and
// whether the type has no field that tells about a failure.
func (b *builder) givenAway(fn *ast.FuncDecl, decode *ast.CallExpr, target ast.Expr) bool {
	if u, ok := ast.Unparen(target).(*ast.UnaryExpr); ok && u.Op == token.AND {
		target = u.X
	}
	id, ok := ast.Unparen(target).(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := b.Info.Uses[id].(*types.Var)
	if !ok || !b.plainAnswer(v.Type(), 2) {
		return false
	}
	returned, looked := false, false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ReturnStmt:
			returned = returned || n.Pos() > decode.End() && b.uses(n, v)
		case *ast.IfStmt:
			looked = looked || n.Pos() > decode.End() && b.uses(n.Cond, v)
		case *ast.SwitchStmt:
			looked = looked || n.Tag != nil && b.uses(n.Tag, v)
		case *ast.RangeStmt:
			looked = looked || b.uses(n.X, v)
		case *ast.CallExpr: // somebody else may look at it
			looked = looked || n.Pos() > decode.End() && b.givesWhole(n, v)
		}
		return true
	})
	return returned && !looked
}

func (b *builder) givesWhole(call *ast.CallExpr, v *types.Var) bool {
	for _, arg := range call.Args {
		if u, ok := arg.(*ast.UnaryExpr); ok {
			arg = u.X
		}
		if b.isVar(arg, v) {
			return true
		}
	}
	return false
}

// plainAnswer: a struct without a field for a failure.
func (b *builder) plainAnswer(t types.Type, depth int) bool {
	switch u := t.Underlying().(type) {
	case *types.Pointer:
		return b.plainAnswer(u.Elem(), depth)
	case *types.Struct:
		for i := range u.NumFields() {
			f := u.Field(i)
			if tellsFailure.MatchString(f.Name()) || tellsFailure.MatchString(u.Tag(i)) || f.Embedded() && depth > 0 && !b.plainAnswer(f.Type(), depth-1) {
				return false
			}
		}
		return u.NumFields() > 0
	}
	return false // a list does not decode from an object with an error
}

// isTerminal: os.Stdout and os.Stderr, where somebody sees what comes.
func (b *builder) isTerminal(e ast.Expr) bool {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	v, ok := b.Info.Uses[sel.Sel].(*types.Var)
	return ok && v.Pkg() != nil && v.Pkg().Path() == "os" && (v.Name() == "Stdout" || v.Name() == "Stderr")
}
