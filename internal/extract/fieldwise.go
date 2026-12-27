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

// fieldwise finds functions that go through the fields of a struct one by one to copy or compare it,
// and leave out one or two.
func (b *builder) fieldwise(s *source) {
	for _, d := range s.ast.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		copies, compares := copying.MatchString(fn.Name.Name), comparing.MatchString(fn.Name.Name)
		if !copies && !compares {
			continue
		}
		// Both ends of the copy, or both values to compare, are of one type.
		sig := b.Info.Defs[fn.Name].(*types.Func).Signature()
		ends := slices.Collect(sig.Params().Variables())
		if sig.Recv() != nil {
			ends = append(ends, sig.Recv())
		}
		for _, v := range ends {
			n := namedOf(v.Type())
			if n == nil {
				continue
			}
			others := ends
			if copies {
				others = slices.Collect(sig.Results().Variables())
			}
			if slices.ContainsFunc(others, func(o *types.Var) bool { return o != v && namedOf(o.Type()) == n }) && b.leavesOut(s, fn, v, n, compares) {
				break
			}
		}
	}
}

var (
	// A copy for something, as in CloneForRange, is another value on purpose.
	copying   = regexp.MustCompile(`^(?i:deep_?|shallow_?)?(?i:clone|copy|dup|duplicate)([A-EG-Z]\w*)?$`)
	comparing = regexp.MustCompile(`^(?i:equals?|isequal)$`)
)

// leavesOut looks for the fields of v that the function does not name. A function that handles the
// struct as a whole as well, with `*v` or in a call, may have them that way.
func (b *builder) leavesOut(s *source, fn *ast.FuncDecl, v *types.Var, n *types.Named, compares bool) bool {
	st, ok := n.Underlying().(*types.Struct)
	if !ok || st.NumFields() < 5 || !b.Own(n.Obj().Pkg()) {
		return false
	}
	named := map[string]bool{}
	bases := map[*ast.Ident]bool{}
	whole := false
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.SelectorExpr:
			if id, ok := ast.Unparen(node.X).(*ast.Ident); ok && b.Info.Uses[id] == v {
				bases[id] = true
				if sel := b.Info.Selections[node]; sel != nil && sel.Kind() != types.FieldVal {
					whole = true // a method of its own may do the rest
				}
			}
			if sel := b.Info.Selections[node]; sel != nil && sel.Kind() == types.FieldVal && namedOf(sel.Recv()) == n {
				named[st.Field(sel.Index()[0]).Name()] = true
			}
		case *ast.BinaryExpr: // v == nil, v == other
			for _, x := range []ast.Expr{node.X, node.Y} {
				if id, ok := ast.Unparen(x).(*ast.Ident); ok && (node.Op == token.EQL || node.Op == token.NEQ) {
					bases[id] = true
				}
			}
		case *ast.CompositeLit:
			if len(node.Elts) == 0 || namedOf(b.Info.TypeOf(node)) != n {
				return true
			}
			for _, e := range node.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					named[kv.Key.(*ast.Ident).Name] = true
				} else {
					whole = true
				}
			}
		}
		return true
	})
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		if id, ok := node.(*ast.Ident); ok && b.Info.Uses[id] == v && !bases[id] {
			whole = true
		}
		return !whole
	})
	if whole {
		return false
	}
	var said strings.Builder
	said.WriteString(fn.Doc.Text())
	for _, g := range s.ast.Comments {
		if g.Pos() > fn.Pos() && g.End() < fn.End() {
			said.WriteString(g.Text())
		}
	}
	if leavesOut.MatchString(fn.Doc.Text()) {
		return false
	}
	var missing []facts.Key
	for f := range st.Fields() {
		if named[f.Name()] || f.Name() == "_" {
			continue
		}
		if compares && canon(f.Type()) == "time.Time" {
			continue
		}
		if syncs(f.Type()) || strings.Contains(said.String(), f.Name()) || f.Embedded() {
			return false
		}
		// `case KindReminder: return false` and copyUnused have thought of the fields Reminder and used.
		if len(f.Name()) > 5 && strings.Contains(s.code(fn.Pos(), fn.End()), f.Name()) || strings.Contains(strings.ToLower(fn.Name.Name), strings.ToLower(f.Name())) {
			return false
		}
		if symbol := b.symbol(f); symbol != "" {
			missing = append(missing, b.key(symbol))
		}
	}
	if len(missing) == 0 || len(missing) > 2 || len(named) < 4 || len(named) < 3*len(missing) {
		return false
	}
	b.out.Fieldwise = append(b.out.Fieldwise, facts.Fieldwise{Func: b.key(b.symbol(b.Info.Defs[fn.Name])), Type: b.key(b.symbol(n.Obj())), Compares: compares,
		Missing: missing, Named: int32(len(named)), Pos: b.span(fn.Name.Pos(), fn.Name.End())})
	return true
}

// syncs: the type is a lock, a channel or the like, which nobody copies.
func syncs(t types.Type) bool {
	if n := namedOf(t); n != nil && n.Obj().Pkg() != nil && (n.Obj().Pkg().Path() == "sync" || n.Obj().Pkg().Path() == "sync/atomic") {
		return true
	}
	_, isChan := t.Underlying().(*types.Chan)
	return isChan
}

// leavesOut finds comments that say that the function does not take everything.
var leavesOut = regexp.MustCompile(`(?i)\b(excluding|except|leaves? out|omits?|does not (copy|include|compare))\b`)
