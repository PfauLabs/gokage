package extract

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"

	"github.com/PfauLabs/gokage/internal/facts"
)

// refs writes down every use of a symbol of the project in a file.
func (b *builder) refs(s *source) {
	for _, d := range s.ast.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			w := walker{b: b, s: s, from: b.key(b.symbol(b.Info.Defs[d.Name]))}
			w.walk(d)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				w := walker{b: b, s: s, from: facts.None}
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					w.from = b.key(b.symbol(b.Info.Defs[spec.Name]))
				case *ast.ValueSpec:
					w.initializer(spec)
				}
				before := len(b.out.Refs)
				w.walk(spec)
				if w.asserts {
					b.blankDecl(s, d, spec, b.out.Refs[before:])
				}
			}
		}
	}
}

// blankDecl writes down a `var _ = ...` that would have to go with the symbols it names.
func (b *builder) blankDecl(s *source, d *ast.GenDecl, spec ast.Spec, refs []facts.Ref) {
	if len(refs) == 0 {
		return
	}
	v := facts.BlankVar{File: s.index, Line: int32(s.line(spec.Pos()))}
	v.CutStart, v.CutEnd = s.cut(d.Doc, d, spec)
	for _, r := range refs {
		v.Uses = append(v.Uses, r.To)
	}
	v.Type = facts.None
	if spec, ok := spec.(*ast.ValueSpec); ok && spec.Type != nil && len(spec.Values) == 1 {
		iface, ok := b.underlying(spec.Type).(*types.Interface)
		if value := namedOf(b.Info.TypeOf(spec.Values[0])); ok && value != nil {
			v.Type = b.typeKey(value)
			for m := range iface.Methods() {
				v.Methods = append(v.Methods, m.Name())
			}
		}
	}
	b.out.Blanks = append(b.out.Blanks, v)
}

// walker visits the code of one declaration and knows the nodes around the current one.
type walker struct {
	b       *builder
	s       *source
	from    facts.Key
	runs    bool
	asserts bool
	stack   []ast.Node
}

// initializer finds who the values of a package variable belong to.
func (w *walker) initializer(spec *ast.ValueSpec) {
	named := false
	for _, name := range spec.Names {
		if name.Name != "_" && !named {
			named = true
			w.from = w.b.key(w.b.symbol(w.b.Info.Defs[name]))
		}
	}
	calls := false
	for _, v := range spec.Values {
		calls = calls || w.b.hasEffect(v)
	}
	w.runs = named && calls
	// `var _ I = (*T)(nil)` and `var _ = helper` keep the compiler quiet and use nothing.
	w.asserts = !named && !calls
}

// hasEffect tells whether building the value runs a function that may do more than that.
func (b *builder) hasEffect(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			if tv := b.Info.Types[n.Fun]; tv.IsType() || tv.IsBuiltin() {
				return true
			}
			if fn := b.callee(n); fn == nil || !onlyBuilds[fn.FullName()] {
				found = true
			}
		}
		return !found
	})
	return found
}

// onlyBuilds lists functions of the standard library that package variables are made with.
var onlyBuilds = map[string]bool{
	"errors.New": true, "errors.Join": true, "fmt.Errorf": true, "fmt.Sprintf": true, "fmt.Sprint": true,
	"regexp.MustCompile": true, "strings.NewReplacer": true, "strings.Repeat": true, "strings.Split": true,
	"strings.Join": true, "strings.Fields": true, "strings.TrimSpace": true, "math/big.NewInt": true, "reflect.TypeOf": true,
	"(reflect.Type).Elem": true, "html/template.New": true, "text/template.New": true, "time.Date": true,
	"math.Inf": true, "math.NaN": true, "net.ParseIP": true, "net/netip.MustParseAddr": true, "net/netip.MustParsePrefix": true, "math.Sqrt": true, "math.Pow": true,
}

// callee is the function or method a call names, nil for function values.
func (b *builder) callee(call *ast.CallExpr) *types.Func {
	fn, _ := b.Info.Uses[calleeName(call)].(*types.Func)
	return fn
}

func calleeName(call *ast.CallExpr) *ast.Ident {
	fun := ast.Unparen(call.Fun)
	switch x := fun.(type) {
	case *ast.IndexExpr:
		fun = x.X
	case *ast.IndexListExpr:
		fun = x.X
	}
	switch x := fun.(type) {
	case *ast.Ident:
		return x
	case *ast.SelectorExpr:
		return x.Sel
	}
	return nil
}

func (w *walker) walk(root ast.Node) {
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil {
			w.stack = w.stack[:len(w.stack)-1]
			return true
		}
		switch n := n.(type) {
		case *ast.Ident:
			w.ident(n)
		case *ast.SelectorExpr:
			w.promoted(n)
		case *ast.CompositeLit:
			w.unkeyed(n)
		case *ast.BinaryExpr:
			if n.Op == token.EQL || n.Op == token.NEQ {
				w.whole(n.X)
				w.whole(n.Y)
			}
			w.computed(n)
		case *ast.MapType:
			w.whole(n.Key)
		case *ast.IncDecStmt:
			w.b.made(w.b.Info.TypeOf(n.X))
		case *ast.AssignStmt:
			if n.Tok != token.ASSIGN && n.Tok != token.DEFINE {
				w.b.made(w.b.Info.TypeOf(n.Lhs[0]))
			}
		case *ast.RangeStmt:
			if t := w.b.Info.TypeOf(n.X); t != nil && isInteger(t) {
				w.b.made(t) // for i := range T(3)
			}
		case *ast.BasicLit:
			w.number(n)
		case *ast.GoStmt:
			w.b.written[n.Go] = n.Call
		case *ast.DeferStmt:
			w.b.written[n.Defer] = n.Call
		case *ast.CallExpr:
			w.b.written[n.Lparen] = n
			if tv := w.b.Info.Types[n.Fun]; tv.IsType() && len(n.Args) == 1 {
				w.converted(tv.Type, n.Args[0])
				if w.b.Info.Types[n.Args[0]].Value == nil {
					w.b.made(tv.Type)
				}
			}
			w.foreignCall(n)
		}
		w.stack = append(w.stack, n)
		return true
	})
}

func (w *walker) foreignCall(call *ast.CallExpr) {
	name := w.b.foreignName(w.b.callee(call))
	if name == "" {
		return
	}
	i := w.b.foreignIndex(name)
	line, column := w.s.place(call.Pos())
	w.b.out.Calls = append(w.b.out.Calls, facts.ForeignCall{From: w.from, Callee: i, File: w.s.index, Line: line, Column: column})
}

func (w *walker) add(o types.Object, at token.Pos, access facts.Access, into string) {
	symbol := w.b.symbol(o)
	if symbol == "" {
		return
	}
	if w.asserts {
		access = facts.Assertion
	}
	line, column := w.s.place(at)
	w.b.out.Refs = append(w.b.out.Refs, facts.Ref{
		From: w.from, To: w.b.key(symbol), Access: access,
		File: w.s.index, Line: line, Column: column, Runs: w.runs, Into: into, For: facts.None,
	})
}

func (w *walker) ident(id *ast.Ident) {
	o := w.b.Info.Uses[id]
	if o == nil {
		// `type T struct{ Embedded }` declares a field and uses a type with one identifier.
		return
	}
	switch o := o.(type) {
	case *types.TypeName:
		access := facts.InType
		if w.isTested(id) {
			access = facts.Tested
		}
		w.add(o, id.Pos(), access, "")
	case *types.Func:
		w.add(o, id.Pos(), w.funcAccess(id), "")
	case *types.Const:
		access := facts.Ordered
		switch w.comparison() {
		case token.ILLEGAL:
			access = facts.Read
		case token.EQL, token.NEQ:
			access = facts.Compared
			if w.isListed() {
				access = facts.Listed
			}
		}
		w.add(o, id.Pos(), access, "")
	case *types.Var:
		access, into := w.valueAccess(id)
		before := len(w.b.out.Refs)
		w.add(o, id.Pos(), access, into)
		if len(w.b.out.Refs) > before {
			r := &w.b.out.Refs[before]
			if access == facts.Write {
				r.Element, r.Fixed = w.intoElement(id), w.setsFixed(id)
			} else if access == facts.Read && o.IsField() {
				r.For = w.serves(id)
			}
		}
	}
}

// isTested: `x.(T)`, `x.(*T)` and `case T:` in a type switch.
func (w *walker) isTested(id *ast.Ident) bool {
	var self ast.Expr = id
	for i := 0; ; i++ {
		switch p := w.parent(i).(type) {
		case *ast.SelectorExpr:
			self = p
		case *ast.StarExpr:
			self = p
		case *ast.TypeAssertExpr:
			return p.Type == self
		case *ast.CaseClause:
			_, ok := w.parent(i + 2).(*ast.TypeSwitchStmt)
			return ok && slices.Contains(p.List, self)
		default:
			return false
		}
	}
}

// comparison gives the operator between the constant that the walk is at and something else, as in
// `x == K` and `x < p.K`. `case K:` counts as ==, and all other places give token.ILLEGAL.
func (w *walker) comparison() token.Token {
	for i := 0; ; i++ {
		switch p := w.parent(i).(type) {
		case *ast.SelectorExpr, *ast.ParenExpr:
		case *ast.CaseClause:
			return token.EQL
		case *ast.BinaryExpr:
			switch p.Op {
			case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
				return p.Op
			}
			return token.ILLEGAL
		default:
			return token.ILLEGAL
		}
	}
}

// isListed tells whether the constant that the walk is at stands with others in a case that does nothing or
// only gives an answer that is the same for all of them, or in `return x == A || x == B`.
func (w *walker) isListed() bool {
	either := false // one of several is enough
	for i := 0; ; i++ {
		switch p := w.parent(i).(type) {
		case *ast.SelectorExpr, *ast.ParenExpr:
		case *ast.BinaryExpr:
			if p.Op == token.LOR {
				either = true
			} else if p.Op != token.EQL {
				return false
			}
		case *ast.ReturnStmt:
			return either
		case *ast.CaseClause:
			if len(p.List) < 2 || len(p.Body) > 1 {
				return false
			}
			if len(p.Body) == 0 {
				return true
			}
			answer, ok := p.Body[0].(*ast.ReturnStmt)
			return ok && !slices.ContainsFunc(answer.Results, func(x ast.Expr) bool {
				tv := w.b.Info.Types[x]
				return !tv.IsNil() && (tv.Value == nil || tv.Value.Kind() != constant.Bool)
			})
		default:
			return false
		}
	}
}

// computed: arithmetic on something that is no constant gives a new value of its type.
func (w *walker) computed(e *ast.BinaryExpr) {
	if tv := w.b.Info.Types[e]; tv.Value == nil {
		w.b.made(tv.Type)
	}
}

// number: a function that writes `state = 2` makes a value without its name.
func (w *walker) number(lit *ast.BasicLit) {
	tv := w.b.Info.Types[lit]
	if tv.Value == nil || len(w.stack) == 0 || w.comparison() != token.ILLEGAL { // the tag of a field has no value
		return
	}
	if _, inFunc := w.stack[0].(*ast.FuncDecl); inFunc && !isZero(tv.Value) {
		w.b.made(tv.Type)
	}
}

func isInteger(t types.Type) bool {
	basic, ok := t.Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsInteger != 0
}

// isZero tells whether a constant is the zero value of its type.
func isZero(v constant.Value) bool {
	switch v.Kind() {
	case constant.Bool:
		return !constant.BoolVal(v)
	case constant.String:
		return constant.StringVal(v) == ""
	case constant.Int, constant.Float, constant.Complex:
		return constant.Sign(v) == 0
	}
	return false
}

// parent gives the i-th node above the current one.
func (w *walker) parent(i int) ast.Node {
	if i >= len(w.stack) {
		return nil
	}
	return w.stack[len(w.stack)-1-i]
}

func (w *walker) funcAccess(id *ast.Ident) facts.Access {
	for i := 0; ; i++ {
		switch p := w.parent(i).(type) {
		case *ast.SelectorExpr, *ast.ParenExpr, *ast.IndexExpr, *ast.IndexListExpr:
		case *ast.CallExpr:
			if calleeName(p) == id {
				return facts.Call
			}
			return facts.Read
		default:
			return facts.Read
		}
	}
}

// valueAccess says what the code around a variable or field does with it.
func (w *walker) valueAccess(id *ast.Ident) (access facts.Access, into string) {
	var self ast.Expr = id
	for i := 0; ; i++ {
		switch p := w.parent(i).(type) {
		case *ast.SelectorExpr:
			if p.Sel != self {
				return facts.Read, "" // something of it is used
			}
			self = p
		case *ast.ParenExpr:
			self = p
		case *ast.IndexExpr:
			if p.X != self {
				return facts.Read, ""
			}
			self = p // `m[k] = v` changes m, `x = m[k]` reads it
		case *ast.KeyValueExpr:
			if p.Key == self && w.isStruct(w.parent(i+1)) {
				return facts.Write, ""
			}
			return facts.Read, ""
		case *ast.AssignStmt:
			if slices.Contains(p.Lhs, self) {
				return facts.Write, ""
			}
			return facts.Read, ""
		case *ast.IncDecStmt:
			return facts.Write, ""
		case *ast.RangeStmt:
			if p.Key == self || p.Value == self {
				return facts.Write, ""
			}
			return facts.Read, ""
		case *ast.UnaryExpr:
			if p.Op != token.AND {
				return facts.Read, ""
			}
			return facts.Address, w.argumentOf(p, i+1)
		case *ast.CallExpr:
			return w.argumentAccess(p, self, i), ""
		default:
			return facts.Read, ""
		}
	}
}

// intoElement: `x.f[k] = v`, `delete(x.f, k)` and `clear(x.f)`.
func (w *walker) intoElement(id *ast.Ident) bool {
	var self ast.Expr = id
	for i := 0; ; i++ {
		switch p := w.parent(i).(type) {
		case *ast.SelectorExpr:
			self = p
		case *ast.ParenExpr:
			self = p
		case *ast.IndexExpr:
			return p.X == self
		case *ast.CallExpr:
			fun, ok := ast.Unparen(p.Fun).(*ast.Ident)
			return ok && (fun.Name == "delete" || fun.Name == "clear")
		default:
			return false
		}
	}
}

func (w *walker) isStruct(n ast.Node) bool {
	lit, ok := n.(*ast.CompositeLit)
	if !ok {
		return false
	}
	_, ok = structOf(w.b.Info.TypeOf(lit))
	return ok
}

func structOf(t types.Type) (*types.Struct, bool) {
	if t == nil {
		return nil, false
	}
	t = t.Underlying()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem().Underlying()
	}
	s, ok := t.(*types.Struct)
	return s, ok
}

// argumentAccess: `delete(m, k)`, `clear(m)` and `s = append(s, x)` change a collection and
// tell nobody what is in it.
func (w *walker) argumentAccess(call *ast.CallExpr, self ast.Expr, i int) facts.Access {
	fun, ok := ast.Unparen(call.Fun).(*ast.Ident)
	if !ok || !w.b.Info.Types[call.Fun].IsBuiltin() || len(call.Args) == 0 || call.Args[0] != self {
		return facts.Read
	}
	switch fun.Name {
	case "delete", "clear":
		return facts.Write
	case "append":
		if assign, ok := w.parent(i + 1).(*ast.AssignStmt); ok && len(assign.Lhs) == 1 &&
			types.ExprString(assign.Lhs[0]) == types.ExprString(self) {
			return facts.Write
		}
	}
	return facts.Read
}

// argumentOf names the foreign function that `&x` at depth i is an argument of.
func (w *walker) argumentOf(e ast.Expr, i int) string {
	if kv, ok := w.parent(i).(*ast.KeyValueExpr); ok {
		return w.fieldOfLibrary(kv, i+1)
	}
	call, ok := w.parent(i).(*ast.CallExpr)
	if !ok || call.Fun == e {
		return ""
	}
	return w.b.foreignName(w.b.callee(call))
}

// fieldOfLibrary names the field that a value in a literal is for, if a library declares it.
func (w *walker) fieldOfLibrary(kv *ast.KeyValueExpr, i int) string {
	lit, ok := w.parent(i).(*ast.CompositeLit)
	key, isName := kv.Key.(*ast.Ident)
	if !ok || !isName || !w.isStruct(lit) {
		return ""
	}
	named := namedOf(w.b.Info.TypeOf(lit))
	if named == nil || named.Obj().Pkg() == nil || w.b.Own(named.Obj().Pkg()) {
		return ""
	}
	return typeName(named) + "." + key.Name
}

// setsFixed: `x.f = 5` or `T{f: []string{"a"}}`.
func (w *walker) setsFixed(id *ast.Ident) bool {
	var self ast.Expr = id
	for i := 0; ; i++ {
		switch p := w.parent(i).(type) {
		case *ast.SelectorExpr:
			self = p
		case *ast.KeyValueExpr:
			return w.fixed(p.Value)
		case *ast.AssignStmt:
			at := slices.Index(p.Lhs, self)
			return at >= 0 && len(p.Lhs) == len(p.Rhs) && p.Tok == token.ASSIGN && w.fixed(p.Rhs[at])
		default:
			return false
		}
	}
}

// fixed tells whether an expression has the same value each time.
func (w *walker) fixed(e ast.Expr) bool {
	same := true
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			tv := w.b.Info.Types[n.Fun]
			same = same && (tv.IsType() || tv.IsBuiltin())
		case *ast.FuncLit:
			same = false
		case *ast.Ident:
			v, ok := w.b.Info.Uses[n].(*types.Var)
			same = same && (!ok || v.IsField())
		}
		return same
	})
	return same
}

// serves finds the field that the value read at id ends up in, None if anything else may
// happen to it.
func (w *walker) serves(id *ast.Ident) facts.Key {
	own := w.b.key(w.b.symbol(w.b.Info.Uses[id]))
	var self, field ast.Expr = id, id
	plain := true // nothing but the value itself has moved so far
	for i := 0; ; i++ {
		switch p := w.parent(i).(type) {
		case *ast.SelectorExpr:
			if p.Sel != self {
				return facts.None
			}
			self, field = p, p
			continue
		case *ast.ParenExpr, *ast.BinaryExpr, *ast.UnaryExpr, *ast.StarExpr:
			if _, ok := p.(*ast.ParenExpr); !ok {
				plain = false
			}
			self = p.(ast.Expr)
		case *ast.CallExpr:
			if !w.b.Info.Types[p.Fun].IsType() {
				if p.Fun == self || !w.b.Info.Types[p.Fun].IsBuiltin() && w.b.foreignName(w.b.callee(p)) == "" {
					return facts.None
				}
				plain = false
			}
			self = p
		case *ast.KeyValueExpr:
			if !plain || p.Value != self || !w.isStruct(w.parent(i+1)) {
				return facts.None
			}
			return w.fieldKey(p.Key)
		case *ast.AssignStmt:
			at := slices.Index(p.Rhs, self)
			if at < 0 || len(p.Lhs) != len(p.Rhs) || p.Tok != token.ASSIGN {
				return facts.None
			}
			to := p.Lhs[at]
			if types.ExprString(to) == types.ExprString(field) {
				return own
			}
			if !plain {
				return facts.None
			}
			return w.fieldKey(to)
		case *ast.IfStmt:
			if p.Cond == self && p.Init == nil && p.Else == nil && onlySets(p.Body, types.ExprString(field)) {
				return own
			}
			return facts.None
		default:
			return facts.None
		}
	}
}

// fieldKey is the field that an expression names.
func (w *walker) fieldKey(e ast.Expr) facts.Key {
	id, ok := e.(*ast.Ident)
	if sel, isSel := e.(*ast.SelectorExpr); isSel {
		id, ok = sel.Sel, true
	}
	if !ok {
		return facts.None
	}
	v, ok := w.b.Info.Uses[id].(*types.Var)
	if !ok || !v.IsField() {
		return facts.None
	}
	return w.b.key(w.b.symbol(v))
}

// onlySets tells whether a block does nothing but to give the field a value.
func onlySets(body *ast.BlockStmt, field string) bool {
	return len(body.List) > 0 && !slices.ContainsFunc(body.List, func(stmt ast.Stmt) bool {
		set, ok := stmt.(*ast.AssignStmt)
		return !ok || len(set.Lhs) != 1 || types.ExprString(set.Lhs[0]) != field
	})
}

// promoted writes down the embedded fields that `x.F` goes through.
func (w *walker) promoted(sel *ast.SelectorExpr) {
	s := w.b.Info.Selections[sel]
	if s == nil || len(s.Index()) < 2 {
		return
	}
	t := s.Recv()
	for _, i := range s.Index()[:len(s.Index())-1] {
		st, ok := structOf(t)
		if !ok {
			return
		}
		w.add(st.Field(i), sel.Sel.Pos(), facts.Read, "")
		t = st.Field(i).Type()
	}
}

// unkeyed: `T{a, b}` sets every field.
func (w *walker) unkeyed(lit *ast.CompositeLit) {
	st, ok := structOf(w.b.Info.TypeOf(lit))
	if !ok || len(lit.Elts) == 0 {
		return
	}
	if _, keyed := lit.Elts[0].(*ast.KeyValueExpr); keyed {
		return
	}
	for i, e := range lit.Elts {
		if i < st.NumFields() {
			w.add(st.Field(i), e.Pos(), facts.Write, "")
		}
	}
}

// whole marks struct types that a comparison or a map key reads as a whole.
func (w *walker) whole(e ast.Expr) {
	t := w.b.Info.TypeOf(e)
	if t == nil {
		return
	}
	if _, ok := t.Underlying().(*types.Struct); !ok {
		return
	}
	if w.s.test {
		w.b.out.TestCompared = append(w.b.out.TestCompared, w.b.structKey(t)...)
		return
	}
	w.b.compared(t)
}

// converted: `T(x)` between struct types carries every field over, and unsafe.Pointer(&x) shows
// them to code outside Go.
func (w *walker) converted(to types.Type, arg ast.Expr) {
	from := w.b.Info.TypeOf(arg)
	if from == nil || w.s.test || types.Identical(from, to) {
		return
	}
	if from == types.Typ[types.UnsafePointer] {
		if _, ok := structOf(to); ok {
			w.b.compared(to) // its bytes come from somewhere else
		}
		return
	}
	if _, ok := structOf(from); !ok {
		return
	}
	if _, ok := structOf(to); ok {
		w.b.compared(from)
		w.b.compared(to)
	} else if to == types.Typ[types.UnsafePointer] {
		w.b.compared(from)
	}
}

// made notes the types without fields that a value of type t consists of.
func (b *builder) made(t types.Type) {
	if t == nil {
		return
	}
	b.reach(t, func(named *types.Named) {
		if _, ok := named.Underlying().(*types.Basic); !ok {
			return
		}
		if k := b.typeKey(named); k != facts.None && !b.isMade[k] {
			b.isMade[k] = true
			b.out.Made = append(b.out.Made, k)
		}
	})
}

func (b *builder) compared(t types.Type) { b.out.Compared = append(b.out.Compared, b.structKey(t)...) }

// structKey is the key of the declared type behind t, if the project has it.
func (b *builder) structKey(t types.Type) []facts.Key {
	if k := b.typeKey(namedOf(t)); k != facts.None {
		return []facts.Key{k}
	}
	return nil
}
