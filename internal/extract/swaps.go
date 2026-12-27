package extract

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// target is a parameter or a result with the value that goes to it.
type target struct {
	v     *types.Var
	value ast.Expr
	// names are those that the value goes by.
	names []string
}

func (t target) fits(v *types.Var) bool { return slices.Contains(t.names, plainName(v.Name())) }

// swapReader finds the pairs of values of one function that stand in each other's place.
type swapReader struct {
	b    *builder
	s    *source
	from facts.Key
	// straight has the pairs that stand where their names say.
	straight map[[2]*types.Var]bool
	pairs    [][2]*types.Var
	found    []facts.Swap
}

func (b *builder) swaps(s *source, fn *ast.FuncDecl, from facts.Key) {
	r := &swapReader{b: b, s: s, from: from, straight: map[[2]*types.Var]bool{}}
	own := b.Info.Defs[fn.Name].(*types.Func)
	ast.PreorderStack(fn.Body, nil, func(n ast.Node, stack []ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if callee := b.callee(n); callee != nil {
				r.compare(facts.ToParams, callee.Origin(), n, r.tuple(callee.Origin().Signature().Params(), n.Args))
			}
		case *ast.AssignStmt:
			if len(n.Rhs) != 1 || len(n.Lhs) < 2 {
				return true
			}
			if call, ok := ast.Unparen(n.Rhs[0]).(*ast.CallExpr); ok {
				if callee := b.callee(call); callee != nil {
					r.compare(facts.OfResults, callee.Origin(), n, r.tuple(callee.Origin().Signature().Results(), n.Lhs))
				}
			}
		case *ast.ReturnStmt:
			if !slices.ContainsFunc(stack, func(n ast.Node) bool { _, ok := n.(*ast.FuncLit); return ok }) && len(n.Results) > 1 {
				r.compare(facts.ToResults, own, n, r.tuple(own.Signature().Results(), n.Results))
			}
		}
		return true
	})
	for i := range r.found {
		r.found[i].Return = r.straight[r.pairs[i]]
	}
	b.out.Swaps = append(b.out.Swaps, r.found...)
}

// tuple gives the values for parameters or results in their order.
func (r *swapReader) tuple(vars *types.Tuple, values []ast.Expr) []target {
	var out []target
	for i := range min(vars.Len(), len(values)) {
		if v := vars.At(i); v.Name() != "" && v.Name() != "_" {
			out = append(out, target{v: v, value: values[i]})
		}
	}
	return out
}

// compare looks for two targets of one type of which each gets what has the name of the other.
func (r *swapReader) compare(kind facts.SwapKind, fn *types.Func, at ast.Node, targets []target) {
	for i := range targets {
		targets[i].names = r.b.namesOf(targets[i].value)
	}
	targets = slices.DeleteFunc(targets, func(t target) bool { return len(t.names) == 0 })
	for i, x := range targets {
		for _, y := range targets[i+1:] {
			if !types.Identical(x.v.Type(), y.v.Type()) {
				continue
			}
			pair := [2]*types.Var{x.v, y.v}
			if x.fits(x.v) || y.fits(y.v) {
				if x.fits(x.v) && y.fits(y.v) {
					r.straight[pair] = true
				}
				continue
			}
			if !x.fits(y.v) || !y.fits(x.v) {
				continue
			}
			code := func(e ast.Expr) string { return r.s.code(e.Pos(), e.End()) }
			r.pairs = append(r.pairs, pair)
			r.found = append(r.found, facts.Swap{Kind: kind, From: r.from, Callee: fn.FullName(), Func: r.b.key(r.b.symbol(fn)), Pos: r.b.span(x.value.Pos(), x.value.End()),
				First: code(x.value), Second: code(y.value), Targets: [2]string{x.v.Name(), y.v.Name()}, Type: canon(x.v.Type()), Explained: r.s.explained(at, at)})
		}
	}
}

func plainName(name string) string { return strings.ToLower(strings.ReplaceAll(name, "_", "")) }

// namesOf gives the names that a value goes by, without capitals: `id` and `userid` for user.ID.
func (b *builder) namesOf(e ast.Expr) []string {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		if e.Name == "_" || e.Name == "nil" {
			return nil
		}
		return []string{plainName(e.Name)}
	case *ast.StarExpr:
		return b.namesOf(e.X)
	case *ast.UnaryExpr:
		if e.Op == token.AND {
			return b.namesOf(e.X)
		}
	case *ast.SelectorExpr:
		return b.memberNames(e, e.Sel.Name)
	case *ast.CallExpr:
		if len(e.Args) == 1 && b.Info.Types[e.Fun].IsType() {
			return b.namesOf(e.Args[0])
		}
		callee := b.callee(e)
		if callee == nil {
			return nil
		}
		sel, ok := ast.Unparen(e.Fun).(*ast.SelectorExpr)
		switch {
		case ok && len(e.Args) == 0 && callee.Signature().Recv() != nil:
			if name := callee.Name(); name != "String" && name != "Hex" && name != "Bytes" {
				return b.memberNames(sel, strings.TrimPrefix(name, "Get"))
			}
			return b.namesOf(sel.X)
		case len(e.Args) == 1 && callee.Pkg() != nil && slices.Contains([]string{"strings", "strconv"}, callee.Pkg().Path()):
			return b.namesOf(e.Args[0]) // a text that is trimmed or converted keeps its name
		}
	}
	return nil
}

// memberNames: user.ID is an ID, and that of a user.
func (b *builder) memberNames(sel *ast.SelectorExpr, member string) []string {
	out := []string{plainName(member)}
	for _, of := range b.namesOf(sel.X) {
		out = append(out, of+plainName(member))
	}
	if n := namedOf(b.Info.TypeOf(sel.X)); n != nil {
		out = append(out, plainName(n.Obj().Name()+member))
	}
	return out
}
