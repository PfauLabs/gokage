package extract

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// shown finds pointers to simple values in calls that may print them, such as
// `fmt.Errorf("no zone %v", zone)` with a *string, and functions that hand their arguments on to
// such a call.
func (b *builder) shown(s *source, fn *ast.FuncDecl, from facts.Key) {
	sig := b.Info.Defs[fn.Name].(*types.Func).Signature()
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee := b.callee(call)
		if callee == nil || !takesAnything(callee.Signature()) {
			return true
		}
		callee = callee.Origin()
		first := callee.Signature().Params().Len() - 1
		if call.Ellipsis.IsValid() {
			if takesAnything(sig) && b.isVar(call.Args[len(call.Args)-1], sig.Params().At(sig.Params().Len()-1)) {
				b.out.Relays = append(b.out.Relays, facts.Relay{From: from, Callee: callee.FullName(), Func: b.key(b.symbol(callee))})
			}
			return true
		}
		if len(call.Args) <= first {
			return true
		}
		verbs := b.formatVerbs(callee, call, first)
		for i, arg := range call.Args[first:] {
			to := simplePointer(b.Info.TypeOf(arg))
			if u, ok := ast.Unparen(arg).(*ast.UnaryExpr); to == nil || ok && u.Op == token.AND {
				continue // `&n` is there to be filled
			}
			if b.isNilAt(fn.Body, arg) {
				continue
			}
			if verbs != nil && !strings.ContainsRune("vsdqtfge", verbs[i]) {
				continue
			}
			b.out.Shown = append(b.out.Shown, facts.Shown{From: from, Pos: b.span(arg.Pos(), arg.End()), Code: s.code(arg.Pos(), arg.End()), Type: canon(to),
				Callee: callee.FullName(), Func: b.key(b.symbol(callee)), Explained: s.explained(call, call)})
		}
		return true
	})
}

// takesAnything tells whether the last parameter is `...any`.
func takesAnything(sig *types.Signature) bool {
	if !sig.Variadic() {
		return false
	}
	list, ok := sig.Params().At(sig.Params().Len() - 1).Type().(*types.Slice)
	if !ok {
		return false
	}
	i, ok := list.Elem().Underlying().(*types.Interface)
	return ok && i.Empty()
}

// formatVerbs gives the verb of each argument, or nil if the call has no constant format.
func (b *builder) formatVerbs(callee *types.Func, call *ast.CallExpr, first int) map[int]rune {
	if first == 0 || !strings.HasSuffix(callee.Name(), "f") {
		return nil
	}
	format := b.Info.Types[call.Args[first-1]].Value
	if format == nil || format.Kind() != constant.String {
		return nil
	}
	return verbsOf(constant.StringVal(format))
}

// simplePointer gives what a pointer to a number, a text or a bool points to. A type that says
// itself how it is printed does so behind a pointer as well.
func simplePointer(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	p, ok := types.Unalias(t).(*types.Pointer)
	if !ok {
		return nil
	}
	if _, ok := p.Elem().Underlying().(*types.Basic); !ok {
		return nil
	}
	for _, method := range []string{"String", "Error", "Format"} {
		if m, _, _ := types.LookupFieldOrMethod(p, true, nil, method); m != nil {
			return nil
		}
	}
	return p.Elem()
}

// isNilAt: the pointer stands where a check has found it nil, as in the else branch of `if p != nil`.
func (b *builder) isNilAt(body *ast.BlockStmt, arg ast.Expr) bool {
	text := types.ExprString(arg)
	within := func(n ast.Node) bool { return n.Pos() <= arg.Pos() && arg.End() <= n.End() }
	return contains(body, func(n ast.Node) bool {
		branch, ok := n.(*ast.IfStmt)
		if !ok || !within(branch) {
			return false
		}
		check, ok := ast.Unparen(branch.Cond).(*ast.BinaryExpr)
		if !ok || !b.Info.Types[check.Y].IsNil() || types.ExprString(check.X) != text {
			return false
		}
		return check.Op == token.EQL && within(branch.Body) || check.Op == token.NEQ && branch.Else != nil && within(branch.Else)
	})
}
