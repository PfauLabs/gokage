package extract

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// fieldwise finds functions that go through the fields of a struct one by one, as their names
// promise, and leave out one or two: a clone, a merge, a comparison or a reset.
func (b *builder) fieldwise(s *source) {
	for _, d := range s.ast.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		job := jobOf(fn.Name.Name)
		if job == "" {
			continue
		}
		sig := b.Info.Defs[fn.Name].(*types.Func).Signature()
		var sources []*types.Var
		if sig.Recv() != nil {
			sources = append(sources, sig.Recv())
		}
		for v := range sig.Params().Variables() {
			sources = append(sources, v)
		}
		counts := map[*types.Named]int{}
		for _, v := range sources {
			if n := namedOf(v.Type()); n != nil {
				counts[n]++
			}
		}
		for v := range sig.Results().Variables() {
			if n := namedOf(v.Type()); n != nil && job == "copy" {
				counts[n]++
			}
		}
		for _, v := range sources {
			n := namedOf(v.Type())
			if n == nil || job != "reset" && counts[n] < 2 || job == "reset" && v != sig.Recv() {
				continue
			}
			if b.leavesOut(s, fn, v, n, job) {
				break
			}
		}
	}
}

var jobs = map[string]*regexp.Regexp{
	"copy":  regexp.MustCompile(`^(?:[a-z]*)(?i:clone|copy|deepcopy|dup|duplicate)(?:[A-Z]\w*)?$`),
	"equal": regexp.MustCompile(`^(?i:equals?|isequal)$|^(?i:equal)[A-Z]\w*$`),
	"merge": regexp.MustCompile(`^(?i:merge|override|overlay|mergewith|applydefaults)(?:[A-Z]\w*)?$`),
	"reset": regexp.MustCompile(`^(?i:reset|clear)$`),
}

func jobOf(name string) string {
	for _, job := range []string{"copy", "equal", "merge", "reset"} {
		if jobs[job].MatchString(name) {
			return job
		}
	}
	return ""
}

// leavesOut looks for the fields of v that the function does not name. A function that handles the
// struct as a whole as well, with `*v` or in a call, may have them that way.
func (b *builder) leavesOut(s *source, fn *ast.FuncDecl, v *types.Var, n *types.Named, job string) bool {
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
		case *ast.KeyValueExpr:
			if id, ok := node.Key.(*ast.Ident); ok {
				if f, ok := b.Info.Uses[id].(*types.Var); ok && f.IsField() {
					named[f.Name()] = true
				}
			}
		case *ast.CompositeLit:
			if len(node.Elts) > 0 && namedOf(b.Info.TypeOf(node)) == n {
				if _, ok := node.Elts[0].(*ast.KeyValueExpr); !ok {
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
	said := fn.Doc.Text()
	for _, g := range s.ast.Comments {
		if g.Pos() > fn.Pos() && g.End() < fn.End() {
			said += g.Text()
		}
	}
	var missing []facts.Key
	for f := range st.Fields() {
		if named[f.Name()] || f.Name() == "_" {
			continue
		}
		if job == "equal" && canon(f.Type()) == "time.Time" {
			continue
		}
		if syncs(f.Type()) || strings.Contains(said, f.Name()) || f.Embedded() {
			return false
		}
		if symbol := b.symbol(f); symbol != "" {
			missing = append(missing, b.key(symbol))
		}
	}
	if len(missing) == 0 || len(missing) > 2 || len(named) < 4 || len(named) < 3*len(missing) {
		return false
	}
	b.out.Fieldwise = append(b.out.Fieldwise, facts.Fieldwise{Func: b.key(b.symbol(b.Info.Defs[fn.Name])), Type: b.key(b.symbol(n.Obj())), Job: job,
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
