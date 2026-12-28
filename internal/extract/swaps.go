package extract

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// target is a parameter, a result or a name in the text of a call, with the value that goes to it.
type target struct {
	name  string
	typ   types.Type
	value ast.Expr
	// names are those that the value goes by.
	names []string
}

func (t target) fits(name string) bool { return slices.Contains(t.names, plainName(name)) }

// swapReader finds the pairs of values of one function that stand in each other's place.
type swapReader struct {
	b    *builder
	s    *source
	fn   *ast.FuncDecl
	from facts.Key
	// told: the comment of the function speaks of an exchange.
	told bool
	// assigned has what the function assigns to each variable, once something asks for it.
	assigned map[types.Object][]ast.Expr
	// straight has the pairs that stand where their names say.
	straight map[swapPlace]bool
	places   []swapPlace
	found    []facts.Swap
}

// swapPlace is a function with two of its targets.
type swapPlace struct {
	fn            *types.Func
	first, second string
}

func (b *builder) swaps(s *source, fn *ast.FuncDecl, from facts.Key) {
	r := &swapReader{b: b, s: s, fn: fn, from: from, told: exchanges.MatchString(fn.Doc.Text()), straight: map[swapPlace]bool{}}
	own := b.Info.Defs[fn.Name].(*types.Func)
	ast.PreorderStack(fn.Body, nil, func(n ast.Node, stack []ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if callee := b.callee(n); callee != nil {
				r.compare(facts.ToParams, callee, n, r.declared(callee.Origin().Signature().Params(), n.Args))
				r.compare(facts.ToNames, callee, n, r.named(callee, n))
				r.compare(facts.ToColumns, callee, n, r.columns(callee, n))
			}
		case *ast.AssignStmt:
			if len(n.Rhs) != 1 || len(n.Lhs) < 2 {
				return true
			}
			if call, ok := ast.Unparen(n.Rhs[0]).(*ast.CallExpr); ok {
				if callee := b.callee(call); callee != nil {
					r.compare(facts.OfResults, callee, n, r.declared(callee.Origin().Signature().Results(), n.Lhs))
				}
			}
		case *ast.ReturnStmt:
			if !slices.ContainsFunc(stack, func(n ast.Node) bool { _, ok := n.(*ast.FuncLit); return ok }) && len(n.Results) > 1 {
				r.compare(facts.ToResults, own, n, r.declared(own.Signature().Results(), n.Results))
			}
		}
		return true
	})
	for i := range r.found {
		r.found[i].Return = r.straight[r.places[i]]
	}
	b.out.Swaps = append(b.out.Swaps, r.found...)
}

// declared pairs parameters or results with the values that they get.
func (r *swapReader) declared(vars *types.Tuple, values []ast.Expr) []target {
	var out []target
	for i := range min(vars.Len(), len(values)) {
		out = append(out, target{name: vars.At(i).Name(), typ: vars.At(i).Type(), value: values[i]})
	}
	return out
}

// compare looks for two targets of one type of which each gets what has the name of the other.
func (r *swapReader) compare(kind facts.SwapKind, fn *types.Func, at ast.Node, targets []target) {
	fn = fn.Origin()
	for i := range targets {
		if t := &targets[i]; t.name != "" && t.name != "_" {
			t.names = r.b.namesOf(t.value)
		}
	}
	targets = slices.DeleteFunc(targets, func(t target) bool { return len(t.names) == 0 })
	for i, x := range targets {
		for _, y := range targets[i+1:] {
			if x.value == y.value || !types.Identical(x.typ, y.typ) {
				continue
			}
			place := swapPlace{fn, x.name, y.name}
			if x.fits(x.name) && y.fits(y.name) {
				r.straight[place] = true
			}
			if x.fits(x.name) || y.fits(y.name) || !x.fits(y.name) || !y.fits(x.name) || kind == facts.ToParams && asks(fn) {
				continue
			}
			code := func(e ast.Expr) string { return r.s.code(e.Pos(), e.End()) }
			r.places = append(r.places, place)
			r.found = append(r.found, facts.Swap{Kind: kind, From: r.from, Callee: fn.FullName(), Func: r.b.key(r.b.symbol(fn)), Pos: r.b.span(x.value.Pos(), x.value.End()),
				First: code(x.value), Second: code(y.value), Targets: [2]string{x.name, y.name}, Type: canon(x.typ), Explained: r.told || r.s.explained(at, at)})
		}
	}
}

// exchanges finds remarks such as "the names are swapped in the SDK".
var exchanges = regexp.MustCompile(`(?i)\b(swap\w*|revers\w*|exchang\w*|mirror\w*|opposite|inverse|other way (a)?round)\b`)

// asks: the function gives one bool and nothing else, as olderThan(have, want) does. The question can be turned around.
func asks(fn *types.Func) bool {
	results := fn.Signature().Results()
	if results.Len() != 1 {
		return false
	}
	t, ok := results.At(0).Type().Underlying().(*types.Basic)
	return ok && t.Kind() == types.Bool
}

func plainName(name string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(name))
}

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
