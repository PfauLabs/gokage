package extract

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// maxText is the size up to which a body may be one of a function that a library has too.
const maxText = 60

// writer prints code in one line, see facts.Text.
type writer struct {
	b *builder
	s *source
	// from and to are the ends of the code. Variables from elsewhere are p0, p1 and so on.
	from, to       token.Pos
	names          map[types.Object]string
	inside, around int
	// ranged: the expression is what a loop goes over, which runs once.
	ranged bool
	values []facts.Operand
	failed bool
}

// text prints a function. It is empty for code that no short helper has.
func (b *builder) text(s *source, fn *ast.FuncDecl) facts.Text {
	w := &writer{b: b, s: s, from: fn.Body.Pos(), to: fn.Body.End(), names: map[types.Object]string{}}
	declare := func(id *ast.Ident, name string) {
		if o := b.Info.Defs[id]; o != nil && id.Name != "_" {
			w.names[o] = name
			w.values = append(w.values, facts.Operand{Text: name, Type: valueType(o.Type()), Code: id.Name})
		}
	}
	for _, f := range fn.Type.Params.List {
		for _, id := range f.Names {
			declare(id, "p"+strconv.Itoa(w.around))
			w.around++
		}
	}
	if fn.Recv != nil && len(fn.Recv.List[0].Names) == 1 {
		declare(fn.Recv.List[0].Names[0], "r")
	}
	text := w.print(fn.Body.List)
	if results := fn.Type.Results; results != nil && text.Code != "" {
		for v := range b.Info.Defs[fn.Name].(*types.Func).Signature().Results().Variables() {
			text.Gives += valueType(v.Type()) + ","
		}
	}
	return text
}

func (w *writer) print(list []ast.Stmt) facts.Text {
	code := w.stmts(list)
	if w.failed {
		return facts.Text{}
	}
	return facts.Text{Code: code, Values: w.values}
}

// valueType names a type. For a slice or map with a name, and for a type parameter that stands
// for one, it is the type behind it: the generic functions of the library take all of them.
func valueType(t types.Type) string {
	under := t.Underlying()
	if param, ok := types.Unalias(t).(*types.TypeParam); ok {
		under = coreOf(param)
	}
	switch under.(type) {
	case *types.Slice, *types.Map:
		return canon(under)
	}
	return canon(t)
}

// coreOf is the []E of a type parameter `S ~[]E`, or nil.
func coreOf(param *types.TypeParam) types.Type {
	constraint, ok := param.Constraint().Underlying().(*types.Interface)
	if !ok || constraint.NumEmbeddeds() != 1 {
		return nil
	}
	union, ok := constraint.EmbeddedType(0).(*types.Union)
	if !ok || union.Len() != 1 {
		return nil
	}
	return union.Term(0).Type()
}

func (w *writer) fail() string {
	w.failed = true
	return ""
}

func (w *writer) stmts(list []ast.Stmt) string {
	parts := make([]string, len(list))
	for i, stmt := range list {
		if w.failed {
			return ""
		}
		parts[i] = w.stmt(stmt)
	}
	return strings.Join(parts, "; ")
}

func (w *writer) block(b *ast.BlockStmt) string { return "{ " + w.stmts(b.List) + " }" }

func (w *writer) stmt(n ast.Stmt) string {
	switch n := n.(type) {
	case *ast.ReturnStmt:
		return strings.TrimSpace("return " + w.exprs(n.Results))
	case *ast.ExprStmt:
		return w.expr(n.X)
	case *ast.AssignStmt:
		if n.Tok != token.DEFINE && slices.ContainsFunc(n.Lhs, w.lasting) {
			return w.fail()
		}
		right := w.exprs(n.Rhs) // `x := x` means another x on the right
		return w.exprs(n.Lhs) + " " + n.Tok.String() + " " + right
	case *ast.IncDecStmt:
		if !w.lasting(n.X) {
			return w.expr(n.X) + n.Tok.String()
		}
	case *ast.BranchStmt:
		if n.Label == nil {
			return n.Tok.String()
		}
	case *ast.BlockStmt:
		return w.block(n)
	case *ast.IfStmt:
		out := "if "
		if n.Init != nil {
			out += w.stmt(n.Init) + "; "
		}
		out += w.expr(n.Cond) + " " + w.block(n.Body)
		if n.Else != nil {
			out += " else " + w.stmt(n.Else)
		}
		return out
	case *ast.RangeStmt:
		w.ranged = true
		over := w.expr(n.X)
		w.ranged = false
		switch {
		case n.Key == nil:
			return "for range " + over + " " + w.block(n.Body)
		case n.Value == nil:
			return "for " + w.expr(n.Key) + " " + n.Tok.String() + " range " + over + " " + w.block(n.Body)
		}
		return "for " + w.expr(n.Key) + ", " + w.expr(n.Value) + " " + n.Tok.String() + " range " + over + " " + w.block(n.Body)
	case *ast.ForStmt:
		if n.Init == nil && n.Cond != nil && n.Post == nil {
			return "for " + w.expr(n.Cond) + " " + w.block(n.Body)
		}
		var parts [3]string
		if n.Init != nil {
			parts[0] = w.stmt(n.Init)
		}
		if n.Cond != nil {
			parts[1] = w.expr(n.Cond)
		}
		if n.Post != nil {
			parts[2] = w.stmt(n.Post)
		}
		return "for " + strings.Join(parts[:], "; ") + " " + w.block(n.Body)
	case *ast.DeclStmt:
		return w.variable(n)
	case *ast.SwitchStmt:
		if n.Init == nil && n.Tag == nil {
			return w.cases(n)
		}
	}
	return w.fail()
}

// lasting tells whether somebody else sees a new value of the expression.
func (w *writer) lasting(e ast.Expr) bool {
	o, isVar := w.b.Info.ObjectOf(identOf(ast.Unparen(e))).(*types.Var)
	if isVar {
		return packageLevel(o)
	}
	ok, _ := w.outer(e)
	return ok
}

// cases prints a switch without a value, which is a chain of conditions.
func (w *writer) cases(n *ast.SwitchStmt) string {
	parts := make([]string, len(n.Body.List))
	for i, stmt := range n.Body.List {
		clause := stmt.(*ast.CaseClause)
		parts[i] = "default: "
		if clause.List != nil {
			parts[i] = "case " + w.exprs(clause.List) + ": "
		}
		parts[i] += w.stmts(clause.Body)
	}
	return "switch { " + strings.Join(parts, "; ") + " }"
}

// variable prints `var x T`.
func (w *writer) variable(n *ast.DeclStmt) string {
	d, ok := n.Decl.(*ast.GenDecl)
	if !ok || d.Tok != token.VAR || len(d.Specs) != 1 {
		return w.fail()
	}
	spec := d.Specs[0].(*ast.ValueSpec)
	if len(spec.Names) != 1 || spec.Type == nil || len(spec.Values) > 0 {
		return w.fail()
	}
	return "var " + w.expr(spec.Names[0]) + " " + w.typ(spec.Type)
}

func (w *writer) exprs(list []ast.Expr) string {
	parts := make([]string, len(list))
	for i, e := range list {
		parts[i] = w.expr(e)
	}
	return strings.Join(parts, ", ")
}

func (w *writer) typ(e ast.Expr) string { return valueType(w.b.Info.TypeOf(e)) }

func (w *writer) expr(e ast.Expr) string {
	e = ast.Unparen(e)
	if w.failed {
		return ""
	}
	if w.b.Info.Types[e].IsType() {
		return w.typ(e)
	}
	text := w.plain(e)
	if w.failed {
		return ""
	}
	t := w.b.Info.TypeOf(e)
	if t == nil {
		return w.fail() // the code has a mistake
	}
	if _, named := w.b.Info.Defs[identOf(e)]; !named && !slices.ContainsFunc(w.values, func(v facts.Operand) bool { return v.Text == text }) {
		if ok, works := w.outer(e); ok {
			w.values = append(w.values, facts.Operand{
				Text: text, Type: valueType(t), Code: w.s.code(e.Pos(), e.End()), Works: works, Through: w.through(e),
			})
		}
	}
	return text
}

// through lists the pointers that an expression reads through.
func (w *writer) through(e ast.Expr) []string {
	var out []string
	ast.Inspect(e, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && w.throughPointer(sel) {
			out = append(out, w.expr(sel.X))
		}
		return true
	})
	return out
}

// throughPointer tells whether reading the field x.f goes through a pointer x.
func (w *writer) throughPointer(e *ast.SelectorExpr) bool {
	s := w.b.Info.Selections[e]
	return s != nil && s.Kind() == types.FieldVal && s.Indirect()
}

func identOf(e ast.Expr) *ast.Ident {
	id, _ := e.(*ast.Ident)
	return id
}

// outer tells whether an expression uses nothing that the code makes, so that it can be an
// argument. Reading an element, dividing and the like may fail, and is left out. works is set
// if a function runs that may do more than compute.
func (w *writer) outer(e ast.Expr) (ok, works bool) {
	switch e := ast.Unparen(e).(type) {
	case *ast.BasicLit:
		return true, false
	case *ast.Ident:
		switch o := w.b.Info.ObjectOf(e).(type) {
		case *types.Const, *types.Nil:
			return true, false
		case *types.Func:
			return packageLevel(o), false
		case *types.Var:
			return !w.within(o), false
		}
	case *ast.SelectorExpr:
		o, isVar := w.b.Info.Uses[e.Sel].(*types.Var)
		if isVar && o.IsField() {
			if w.throughPointer(e) && !isPointer(w.b.Info.TypeOf(e.X)) {
				return false, false // through an embedded pointer
			}
			return w.outer(e.X)
		}
		return w.b.Info.Uses[e.Sel] != nil && packageLevel(w.b.Info.Uses[e.Sel]), false
	case *ast.UnaryExpr:
		if e.Op != token.ARROW && e.Op != token.AND {
			return w.outer(e.X)
		}
	case *ast.BinaryExpr:
		switch e.Op {
		case token.QUO, token.REM, token.SHL, token.SHR:
			return w.b.Info.Types[e].Value != nil, false
		}
		return w.allOuter(e.X, e.Y)
	case *ast.CompositeLit:
		if _, isSlice := w.b.Info.TypeOf(e).Underlying().(*types.Slice); isSlice {
			return w.allOuter(e.Elts...)
		}
	case *ast.CallExpr:
		ok, works := w.allOuter(e.Args...)
		if fun := w.b.Info.Types[e.Fun]; fun.IsType() || fun.IsBuiltin() && calleeName(e).Name == "len" {
			return ok, works
		}
		fn := w.b.callee(e)
		if fn == nil {
			return false, false
		}
		if sel, isSel := ast.Unparen(e.Fun).(*ast.SelectorExpr); isSel && fn.Signature().Recv() != nil {
			on, _ := w.outer(sel.X)
			return ok && on, true
		}
		return ok, works || !onlyComputes(fn)
	}
	return false, false
}

func (w *writer) allOuter(list ...ast.Expr) (ok, works bool) {
	for _, e := range list {
		fine, more := w.outer(e)
		if !fine {
			return false, false
		}
		works = works || more
	}
	return true, works
}

func inStdlib(fn *types.Func) bool {
	if fn.Pkg() == nil {
		return true // error.Error
	}
	first, _, _ := strings.Cut(fn.Pkg().Path(), "/")
	return !strings.Contains(first, ".")
}

// onlyComputes: calling the function once more or once less makes no difference.
func onlyComputes(fn *types.Func) bool {
	if fn.Pkg() == nil {
		return false
	}
	switch fn.Pkg().Path() {
	case "strings", "bytes", "strconv", "path", "path/filepath", "slices", "maps", "unicode":
		return fn.Signature().Results().Len() == 1
	}
	return false
}

// within tells whether the printed code makes the variable.
func (w *writer) within(o types.Object) bool { return w.from <= o.Pos() && o.Pos() < w.to }

func (w *writer) plain(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return w.name(e)
	case *ast.BasicLit:
		return e.Value
	case *ast.SelectorExpr:
		o := w.b.Info.Uses[e.Sel]
		if o != nil && packageLevel(o) {
			return o.Pkg().Path() + "." + o.Name()
		}
		if o != nil {
			return w.expr(e.X) + "." + o.Name()
		}
	case *ast.CallExpr:
		if fn := w.b.callee(e); fn != nil && !w.ranged && !inStdlib(fn) {
			return w.fail() // a short helper with a twin in the library needs no other
		}
		dots := ""
		if e.Ellipsis != token.NoPos {
			dots = "..."
		}
		return w.expr(e.Fun) + "(" + w.exprs(e.Args) + dots + ")"
	case *ast.IndexExpr:
		return w.element(e.X) + "[" + w.expr(e.Index) + "]"
	case *ast.SliceExpr:
		if e.Slice3 {
			return w.fail()
		}
		return w.element(e.X) + "[" + w.optional(e.Low) + ":" + w.optional(e.High) + "]"
	case *ast.StarExpr:
		return "*" + w.expr(e.X)
	case *ast.UnaryExpr:
		if e.Op != token.ARROW {
			return e.Op.String() + w.operand(e.X)
		}
	case *ast.BinaryExpr:
		return w.binary(e)
	case *ast.CompositeLit:
		if e.Type == nil || !w.b.Info.Types[e.Type].IsType() {
			return w.fail()
		}
		if _, isSlice := w.b.Info.TypeOf(e.Type).Underlying().(*types.Slice); isSlice || len(e.Elts) == 0 {
			return w.typ(e.Type) + "{" + w.exprs(e.Elts) + "}"
		}
	case *ast.FuncLit:
		return w.function(e)
	}
	return w.fail()
}

// element prints what an index belongs to: *p[i] is not (*p)[i].
func (w *writer) element(e ast.Expr) string {
	if _, ok := ast.Unparen(e).(*ast.StarExpr); ok {
		return "(" + w.expr(e) + ")"
	}
	return w.expr(e)
}

func (w *writer) optional(e ast.Expr) string {
	if e == nil {
		return ""
	}
	return w.expr(e)
}

func (w *writer) operand(e ast.Expr) string {
	if _, ok := ast.Unparen(e).(*ast.BinaryExpr); ok {
		return "(" + w.expr(e) + ")"
	}
	return w.expr(e)
}

func (w *writer) binary(e *ast.BinaryExpr) string {
	x, y, op := w.operand(e.X), w.operand(e.Y), e.Op
	switch op {
	case token.EQL, token.NEQ:
		if cmp.Or(cmp.Compare(w.rank(e.X), w.rank(e.Y)), cmp.Compare(x, y)) > 0 {
			x, y = y, x
		}
	case token.GTR:
		x, y, op = y, x, token.LSS
	case token.GEQ:
		x, y, op = y, x, token.LEQ
	}
	return x + " " + op.String() + " " + y
}

// rank puts literals first and what the code computes last.
func (w *writer) rank(e ast.Expr) int {
	e = ast.Unparen(e)
	if _, ok := e.(*ast.BasicLit); ok || w.b.Info.Types[e].IsNil() {
		return 0
	}
	if ok, _ := w.outer(e); ok {
		return 1
	}
	return 2
}

func (w *writer) function(e *ast.FuncLit) string {
	var params []string
	for _, f := range e.Type.Params.List {
		for _, name := range f.Names {
			params = append(params, w.name(name))
		}
	}
	return "func(" + strings.Join(params, ", ") + ") " + w.block(e.Body)
}

func (w *writer) name(id *ast.Ident) string {
	o := w.b.Info.ObjectOf(id)
	switch {
	case id.Name == "_":
		return "_"
	case o == nil:
		return w.fail()
	case o.Pkg() == nil:
		return o.Name()
	case packageLevel(o):
		return o.Pkg().Path() + "." + o.Name()
	}
	name, ok := w.names[o]
	if !ok {
		if w.within(o) {
			name = "v" + strconv.Itoa(w.inside)
			w.inside++
		} else {
			name = "p" + strconv.Itoa(w.around)
			w.around++
		}
		w.names[o] = name
	}
	return name
}

// keyLists finds places inside of longer functions that collect values in a new variable with
// a loop and then call a function with it, such as one that sorts.
func (b *builder) keyLists(s *source, fn *ast.FuncDecl, from facts.Key) {
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		var list []ast.Stmt
		switch n := n.(type) {
		case *ast.BlockStmt:
			list = n.List
		case *ast.CaseClause:
			list = n.Body
		case *ast.CommClause:
			list = n.Body
		}
		for i := range max(0, len(list)-2) {
			_, isLoop := list[i+1].(*ast.RangeStmt)
			_, isCall := list[i+2].(*ast.ExprStmt)
			if !isLoop || !isCall {
				continue
			}
			w := &writer{b: b, s: s, from: list[i].Pos(), to: list[i+2].End(), names: map[types.Object]string{}}
			made := w.declared(list[i])
			if made == nil || !unnamed(b.Info.TypeOf(made)) {
				continue
			}
			if text := w.print(list[i : i+3]); text.Code != "" {
				text.Code += "; return " + w.names[b.Info.Defs[made]]
				b.out.KeyLists = append(b.out.KeyLists, facts.KeyList{Func: from, Name: made.Name, Text: text, Pos: b.span(made.Pos(), made.End())})
			}
		}
		return true
	})
}

// unnamed: the variable keeps its type if it gets its value from the library.
func unnamed(t types.Type) bool {
	_, ok := types.Unalias(t).(*types.Slice)
	return ok
}

// declared is the variable that `x := ...` or `var x T` makes.
func (w *writer) declared(n ast.Stmt) *ast.Ident {
	switch n := n.(type) {
	case *ast.AssignStmt:
		if id, ok := n.Lhs[0].(*ast.Ident); ok && len(n.Lhs) == 1 && w.b.Info.Defs[id] != nil {
			return id
		}
	case *ast.DeclStmt:
		if d, ok := n.Decl.(*ast.GenDecl); ok && d.Tok == token.VAR && len(d.Specs) == 1 {
			if spec := d.Specs[0].(*ast.ValueSpec); len(spec.Names) == 1 {
				return spec.Names[0]
			}
		}
	}
	return nil
}
