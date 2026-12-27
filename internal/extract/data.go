package extract

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// data writes down how the functions of a production file move data: which arguments seem to be
// in the wrong place, which pointers may be printed, and which maps stand for a type.
func (b *builder) data(s *source) {
	for _, d := range s.ast.Decls {
		if d, ok := d.(*ast.GenDecl); ok {
			b.initialMaps(d)
		}
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		from := b.key(b.symbol(b.Info.Defs[fn.Name]))
		b.swaps(s, fn, from)
		b.shown(s, fn, from)
		b.openMaps(s, fn, from)
	}
}

func (b *builder) swaps(s *source, fn *ast.FuncDecl, from facts.Key) {
	// straight has the pairs of arguments that stand where their names say.
	type pair struct {
		callee *types.Func
		p, q   int
	}
	straight := map[pair]bool{}
	var found []facts.Swap
	var pairs []pair
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee := b.callee(call)
		if callee == nil {
			return true
		}
		params := callee.Signature().Params()
		last := min(params.Len(), len(call.Args))
		for i := range last {
			for j := i + 1; j < last; j++ {
				p, q := params.At(i), params.At(j)
				x, y := argName(call.Args[i]), argName(call.Args[j])
				if x == "" || y == "" || !types.Identical(p.Type(), q.Type()) {
					continue
				}
				if strings.EqualFold(x, p.Name()) && strings.EqualFold(y, q.Name()) {
					straight[pair{callee.Origin(), i, j}] = true
				}
				if !strings.EqualFold(x, q.Name()) || !strings.EqualFold(y, p.Name()) {
					continue
				}
				pairs = append(pairs, pair{callee.Origin(), i, j})
				found = append(found, facts.Swap{From: from, Callee: callee.Origin().FullName(), Func: b.key(b.symbol(callee)),
					Pos: b.span(call.Args[i].Pos(), call.Args[i].End()), First: s.code(call.Args[i].Pos(), call.Args[i].End()),
					Second: s.code(call.Args[j].Pos(), call.Args[j].End()), Params: [2]string{p.Name(), q.Name()}, Type: canon(p.Type()),
					Explained: s.explained(call, call)})
			}
		}
		return true
	})
	for i := range found {
		found[i].Return = straight[pairs[i]]
	}
	b.out.Swaps = append(b.out.Swaps, found...)
}

// argName is the name of a variable or field.
func argName(e ast.Expr) string {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	}
	return ""
}

func isOpenMap(t types.Type) bool {
	if t == nil {
		return false // the code has a mistake
	}
	m, ok := t.Underlying().(*types.Map)
	if !ok {
		return false
	}
	key, named := m.Key().Underlying().(*types.Basic)
	return named && key.Kind() == types.String && isAny(m.Elem())
}

func isAny(t types.Type) bool {
	if t == nil {
		return false
	}
	i, ok := t.Underlying().(*types.Interface)
	return ok && i.Empty()
}

// holdsOpenMaps: map[string]any or a slice of them.
func holdsOpenMaps(t types.Type) bool {
	if list, ok := t.Underlying().(*types.Slice); ok {
		t = list.Elem()
	}
	return isOpenMap(t)
}

// mapReader follows the variables of type map[string]any through a function.
type mapReader struct {
	b     *builder
	s     *source
	fn    *ast.FuncDecl
	from  facts.Key
	index map[types.Object]int
	maps  []facts.OpenMap
	// keys has the asserted types for the keys of each map.
	keys []map[string]string
	// nested holds variables whose value comes out of a map.
	nested map[types.Object]mapPath
}

// mapPath is a value inside of a map: which one it is, and the keys that lead to it.
type mapPath struct {
	at   int
	path string
}

func (b *builder) openMaps(s *source, fn *ast.FuncDecl, from facts.Key) {
	r := &mapReader{b: b, s: s, fn: fn, from: from, index: map[types.Object]int{}, nested: map[types.Object]mapPath{}}
	i := int32(0)
	for _, f := range fn.Type.Params.List {
		for _, name := range f.Names {
			r.add(b.Info.Defs[name], name, i)
			i++
		}
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if v, ok := b.Info.ObjectOf(id).(*types.Var); ok && !v.IsField() && (b.Info.Defs[id] != nil || packageLevel(v)) {
				r.add(v, id, -1)
			}
		}
		return true
	})
	if len(r.maps) == 0 {
		return
	}
	// Variables are defined before their use, so one pass in order finds the nested ones.
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if len(n.Rhs) == 1 {
				r.bind(n.Lhs[0], n.Rhs[0], "")
			}
		case *ast.RangeStmt:
			if n.Value != nil {
				r.bind(n.Value, n.X, "[]")
			}
		}
		return true
	})
	var stack []ast.Node
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		if id, ok := n.(*ast.Ident); ok && b.Info.Uses[id] != nil {
			if p, ok := r.value(id); ok {
				r.use(p, id, stack)
			}
		}
		return true
	})
	for i, m := range r.maps {
		for _, path := range slices.Sorted(maps.Keys(r.keys[i])) {
			m.Keys = append(m.Keys, facts.OpenKey{Path: path, Type: r.keys[i][path]})
		}
		if len(m.Keys) > 0 || len(m.Into) > 0 || m.Var != facts.None {
			b.out.OpenMaps = append(b.out.OpenMaps, m)
		}
	}
}

// initialMaps finds the variables of a package that have entries from the start.
func (b *builder) initialMaps(d *ast.GenDecl) {
	for _, spec := range d.Specs {
		v, ok := spec.(*ast.ValueSpec)
		if !ok || len(v.Values) != len(v.Names) {
			continue
		}
		for i, id := range v.Names {
			if o := b.Info.Defs[id]; o != nil && b.symbol(o) != "" && holdsOpenMaps(o.Type()) && !b.isEmptyMap(v.Values[i]) {
				b.out.OpenMaps = append(b.out.OpenMaps, facts.OpenMap{
					Func: facts.None, Param: -1, Var: b.key(b.symbol(o)), Pos: b.span(id.Pos(), id.End()), Name: id.Name, Open: true,
				})
			}
		}
	}
}

func (r *mapReader) add(o types.Object, id *ast.Ident, param int32) {
	if _, known := r.index[o]; known || o == nil || id.Name == "_" || !holdsOpenMaps(o.Type()) {
		return
	}
	m := facts.OpenMap{Func: r.from, Param: param, Var: facts.None, Pos: r.b.span(id.Pos(), id.End()), Name: id.Name}
	if packageLevel(o) {
		symbol := r.b.symbol(o)
		if symbol == "" {
			return
		}
		m.Var = r.b.key(symbol)
	}
	r.index[o] = len(r.maps)
	r.maps, r.keys = append(r.maps, m), append(r.keys, map[string]string{})
}

// bind remembers a new variable for a value inside of a map, or for one element of it.
func (r *mapReader) bind(to, from ast.Expr, element string) {
	id, ok := to.(*ast.Ident)
	if !ok || id.Name == "_" {
		return
	}
	p, ok := r.value(from)
	switch _, isIndex := ast.Unparen(from).(*ast.IndexExpr); {
	case !ok, p.path == "" && !isIndex && (element == "" || isOpenMap(r.b.Info.TypeOf(from))):
		return // another name for the whole map is a use of its own
	case p.path != "":
		p.path += element
	}
	if o := r.b.Info.ObjectOf(id); o != nil {
		r.nested[o] = p
	}
}

// value finds out which part of which map an expression is.
func (r *mapReader) value(e ast.Expr) (mapPath, bool) {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		o := r.b.Info.ObjectOf(e)
		if p, ok := r.nested[o]; ok {
			return p, true
		}
		i, ok := r.index[o]
		return mapPath{at: i}, ok
	case *ast.TypeAssertExpr:
		if e.Type != nil {
			return r.value(e.X)
		}
	case *ast.IndexExpr:
		p, ok := r.value(e.X)
		return mapPath{p.at, r.inside(p.path, e)}, ok
	}
	return mapPath{}, false
}

// inside adds an index to a path. The elements of a list of maps are the maps themselves.
func (r *mapReader) inside(path string, e *ast.IndexExpr) string {
	key := r.b.Info.Types[e.Index].Value
	switch {
	case key != nil && key.Kind() == constant.String && path == "":
		return constant.StringVal(key)
	case key != nil && key.Kind() == constant.String:
		return path + "." + constant.StringVal(key)
	case path == "":
		return ""
	}
	return path + "[]"
}

// found notes what the code takes a value for.
func (r *mapReader) found(p mapPath, as string) {
	if known, ok := r.keys[p.at][p.path]; ok && known != as {
		as = ""
	}
	r.keys[p.at][p.path] = as
}

// use looks at the code around a use of a map or of a value out of it: a constant key, a type
// assertion, a decoder, a call, or something that needs the map as it is.
func (r *mapReader) use(p mapPath, id *ast.Ident, stack []ast.Node) {
	m, info := &r.maps[p.at], r.b.Info
	var node ast.Expr = id
	raw := p.path != "" && isAny(info.TypeOf(id)) // nobody has said yet what it is
	up := len(stack) - 2
climb:
	for ; up >= 0; up-- {
		switch parent := stack[up].(type) {
		case *ast.ParenExpr:
		case *ast.TypeAssertExpr:
			as := ""
			if parent.Type != nil && info.Types[parent.Type].IsType() {
				as = canon(info.TypeOf(parent.Type))
			}
			r.found(p, as)
			raw = false
		case *ast.IndexExpr:
			if parent.X != node {
				break climb // the value is a key of something else
			}
			if isOpenMap(info.TypeOf(node)) && info.Types[parent.Index].Value == nil {
				m.Open = true
				return
			}
			p.path = r.inside(p.path, parent)
			raw = p.path != "" && isAny(info.TypeOf(parent))
		default:
			break climb
		}
		node = stack[up].(ast.Expr)
	}
	if a, ok := stack[up].(*ast.AssignStmt); ok && len(a.Lhs) == 2 && a.Rhs[0] == node && p.path != "" && isIndex(node) && r.asksPresence(a.Lhs[0]) {
		r.found(p, "")
		return
	}
	if a, ok := stack[up].(*ast.AssignStmt); ok && slices.Contains(a.Lhs, node) {
		_, isVar := node.(*ast.Ident)
		m.Open = m.Open || !isVar || p.path == "" && !r.b.isEmptyMap(a.Rhs[0])
		return
	}
	switch {
	case raw && !r.looksOnly(stack[up]) && !r.prints(stack[up]):
		r.found(p, "")
	case p.path == "" && !r.looksOnly(stack[up]):
		r.whole(m, node, stack[:up+1])
	case p.path != "" && isOpenMap(info.TypeOf(node)):
		m.Open = m.Open || r.takesPart(stack[up], node)
		if call, ok := stack[up].(*ast.CallExpr); ok {
			r.into(m, call, node, p.path)
		}
	}
}

// looksOnly tells whether code compares a value, or gives it a name under which it is followed.
func (r *mapReader) looksOnly(parent ast.Node) bool {
	switch parent := parent.(type) {
	case *ast.BinaryExpr, *ast.SwitchStmt, *ast.CaseClause:
		return true
	case *ast.AssignStmt:
		id, ok := parent.Lhs[0].(*ast.Ident)
		if !ok || len(parent.Rhs) != 1 {
			return false
		}
		_, followed := r.nested[r.b.Info.ObjectOf(id)]
		return followed || id.Name == "_"
	}
	return false
}

// takesPart tells whether code needs a map inside of the map as it is: it goes through all entries,
// or puts it with others.
func (r *mapReader) takesPart(parent ast.Node, node ast.Expr) bool {
	switch parent := parent.(type) {
	case *ast.RangeStmt:
		return parent.X == node
	case *ast.CallExpr:
		return r.b.Info.Types[parent.Fun].IsBuiltin() && calleeName(parent).Name == "append"
	}
	return false
}

// prints tells whether a call takes any number of values of any type, as fmt.Println does. That
// says nothing about the type of one.
func (r *mapReader) prints(n ast.Node) bool {
	call, ok := n.(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := r.b.callee(call)
	if fn == nil || r.b.symbol(fn) != "" || !fn.Signature().Variadic() {
		return false
	}
	params := fn.Signature().Params()
	list, ok := params.At(params.Len() - 1).Type().(*types.Slice)
	return ok && isAny(list.Elem())
}

// whole looks at code that takes a map as it is.
func (r *mapReader) whole(m *facts.OpenMap, node ast.Expr, stack []ast.Node) {
	b, up := r.b, len(stack)-1
	switch parent := stack[up].(type) {
	case *ast.RangeStmt:
		if !isOpenMap(b.Info.TypeOf(node)) {
			return // the maps of a list one by one
		}
	case *ast.UnaryExpr:
		if call, ok := stack[up-1].(*ast.CallExpr); ok && parent.Op == token.AND {
			if fn := b.callee(call); fn != nil && b.symbol(fn) == "" && m.Decoder == "" {
				m.Decoder = fn.Origin().FullName()
				m.Fallback = r.fallsBack(call)
				return
			}
		}
	case *ast.CallExpr:
		if b.Info.Types[parent.Fun].IsBuiltin() && calleeName(parent).Name == "len" {
			// `len(m) != 3` wants to know of keys that nobody has asked for.
			against, ok := stack[up-1].(*ast.BinaryExpr)
			m.Open = m.Open || isOpenMap(b.Info.TypeOf(node)) && ok && !b.isZeroConst(against.X) && !b.isZeroConst(against.Y)
			return
		}
		if r.into(m, parent, node, "") {
			return
		}
	}
	m.Open = true
}

// into notes a call of a function of the workspace with the map at a path.
func (r *mapReader) into(m *facts.OpenMap, call *ast.CallExpr, arg ast.Expr, path string) bool {
	fn := r.b.callee(call)
	if fn == nil || r.b.symbol(fn) == "" {
		return false
	}
	m.Into = append(m.Into, facts.MapArg{Path: path, Func: r.b.key(r.b.symbol(fn)), Param: int32(slices.Index(call.Args, arg))})
	return true
}

// asksPresence tells whether code that looks a key up tells a missing one from one with a value of another
// type, which a struct does not: `_, ok := m["key"]`, or a value whose type it asks for in a way of its own.
func (r *mapReader) asksPresence(value ast.Expr) bool {
	id, ok := value.(*ast.Ident)
	if !ok || id.Name == "_" {
		return ok
	}
	o := r.b.Info.ObjectOf(id)
	wrong := map[types.Object]bool{} // set when the value has the expected type
	typed := contains(r.fn.Body, func(n ast.Node) bool {
		as, ok := n.(*ast.TypeAssertExpr)
		return ok && r.b.isVar(as.X, o)
	})
	return !typed || contains(r.fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if len(n.Lhs) == 2 && len(n.Rhs) == 1 {
				as, ok := ast.Unparen(n.Rhs[0]).(*ast.TypeAssertExpr)
				if is, named := n.Lhs[1].(*ast.Ident); ok && named && r.b.isVar(as.X, o) {
					wrong[r.b.Info.ObjectOf(is)] = is.Name != "_"
				}
			}
		case *ast.UnaryExpr:
			is, ok := ast.Unparen(n.X).(*ast.Ident)
			return ok && n.Op == token.NOT && wrong[r.b.Info.Uses[is]]
		case *ast.IfStmt:
			as, ok := n.Init.(*ast.AssignStmt)
			if !ok || n.Else == nil || len(as.Rhs) != 1 {
				return false
			}
			t, ok := ast.Unparen(as.Rhs[0]).(*ast.TypeAssertExpr)
			return ok && r.b.isVar(t.X, o)
		}
		return false
	})
}

func isIndex(e ast.Expr) bool {
	_, ok := ast.Unparen(e).(*ast.IndexExpr)
	return ok
}

// lenient finds remarks of code that takes what it can get.
var lenient = regexp.MustCompile(`(?i)\b(lenient\w*|tolera\w+|best[- ]effort|opportunistic\w*|shapes|whichever|mismatch\w*|loose(ly)?)\b`)

// fallsBack tells whether a call that decodes data does so after another try with the same data, or whether
// a comment says that the code takes what it finds.
func (r *mapReader) fallsBack(call *ast.CallExpr) bool {
	if lenient.MatchString(r.fn.Doc.Text()) || r.s.commented(call, call, lenient.MatchString) {
		return true
	}
	callee, again := r.b.callee(call), false
	ast.Inspect(r.fn.Body, func(n ast.Node) bool {
		before, ok := n.(*ast.CallExpr)
		if ok && before.End() < call.Pos() && len(before.Args) == 2 && len(call.Args) == 2 && r.b.callee(before) == callee &&
			r.sameValue(before.Args[0], call.Args[0]) {
			again = true
		}
		return !again
	})
	return again
}

// sameValue tells whether two expressions are written alike and speak of the same variables.
func (r *mapReader) sameValue(x, y ast.Expr) bool {
	names := func(e ast.Expr) (out []types.Object) {
		ast.Inspect(e, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				out = append(out, r.b.Info.ObjectOf(id))
			}
			return true
		})
		return out
	}
	return types.ExprString(x) == types.ExprString(y) && slices.Equal(names(x), names(y))
}

// isEmptyMap: nil, map[string]any{} or make(map[string]any).
func (b *builder) isEmptyMap(e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.CompositeLit:
		return len(e.Elts) == 0
	case *ast.CallExpr:
		return b.Info.Types[e.Fun].IsBuiltin() && calleeName(e).Name == "make"
	}
	return b.Info.Types[e].IsNil()
}

func (b *builder) isZeroConst(e ast.Expr) bool {
	v := b.Info.Types[e].Value
	return v != nil && isZero(v)
}
