package extract

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/PfauLabs/gokage/internal/facts"
)

// contextKeys notes which values the code puts into a context and which ones it asks for, by keys of a
// type of the workspace.
func (b *builder) contextKeys(s *source) {
	funcs := map[ast.Expr]bool{}
	ast.Inspect(s.ast, func(n ast.Node) bool {
		if as, ok := n.(*ast.TypeAssertExpr); ok && as.Type != nil {
			_, funcs[as.X] = b.underlying(as.Type).(*types.Signature)
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn := b.callee(call)
		if fn == nil {
			return true
		}
		switch {
		case fn.FullName() == "context.WithValue" && len(call.Args) == 3:
			b.contextKey(call.Args[1], true, false)
		case fn.Name() == "Value" && len(call.Args) == 1 && fn.Signature().Recv() != nil && b.symbol(fn) == "" && isAny(fn.Signature().Params().At(0).Type()):
			b.contextKey(call.Args[0], false, funcs[call])
		}
		return true
	})
}

func (b *builder) contextKey(arg ast.Expr, set, isFunc bool) {
	arg = ast.Unparen(arg)
	t := b.Info.TypeOf(arg)
	named := namedOf(t)
	if named == nil {
		return
	}
	owner := b.symbol(named.Obj())
	if owner == "" {
		return
	}
	k := facts.ContextKey{Type: b.key(owner), Named: facts.None, Set: set, Func: isFunc, Pos: b.span(arg.Pos(), arg.End())}
	if u, ok := arg.(*ast.UnaryExpr); ok && u.Op == token.AND {
		arg = ast.Unparen(u.X)
	}
	var id *ast.Ident
	switch e := arg.(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	}
	fields, isStruct := t.Underlying().(*types.Struct)
	value := b.Info.Types[arg].Value
	o := b.Info.Uses[id]
	switch {
	case value != nil:
		k.ID = canon(t) + " " + value.ExactString()
		if symbol := b.symbol(o); symbol != "" {
			k.Named = b.key(symbol)
		}
	case isStruct && fields.NumFields() == 0:
		k.ID = canon(t)
	case o != nil && packageLevel(o) && b.symbol(o) != "":
		k.ID = b.symbol(o)
		k.Named = b.key(k.ID)
	}
	b.out.ContextKeys = append(b.out.ContextKeys, k)
}
