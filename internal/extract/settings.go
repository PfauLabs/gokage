package extract

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// settings writes down where a production file declares something with a library and asks for
// it, both by its name.
func (b *builder) settings(s *source) {
	says := map[int]string{}
	for _, g := range s.ast.Comments {
		says[s.line(g.End())] = g.Text()
	}
	for _, d := range s.ast.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			r := nameReader{b: b, s: s, says: says, from: b.key(b.symbol(b.Info.Defs[d.Name])), root: d, named: map[ast.Expr]bool{}}
			r.walk()
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				// A constant only names the name.
				if spec, ok := spec.(*ast.ValueSpec); ok && d.Tok == token.VAR {
					r := nameReader{b: b, s: s, says: says, from: b.key(b.symbol(b.Info.Defs[spec.Names[0]])), root: spec, named: map[ast.Expr]bool{}}
					r.walk()
				}
			}
		}
	}
}

// nameReader visits the code of one declaration.
type nameReader struct {
	b *builder
	s *source
	// says holds the comments by their last lines.
	says  map[int]string
	from  facts.Key
	root  ast.Node
	stack []ast.Node
	// named holds the expressions that are names of a NameUse.
	named map[ast.Expr]bool
	// reads counts the uses of variables other than to set them.
	reads map[types.Object]int
	// values holds what local variables are set to, for `range x` the x.
	values map[types.Object][]ast.Expr
}

var nameLike = regexp.MustCompile(`^[A-Za-z][\w-]*(\.[\w-]+)*\.?$`)

func isName(text string) bool { return len(text) <= 60 && nameLike.MatchString(text) }

func (r *nameReader) walk() {
	ast.Inspect(r.root, func(n ast.Node) bool {
		if n == nil {
			r.stack = r.stack[:len(r.stack)-1]
			return true
		}
		switch n := n.(type) {
		case *ast.CallExpr:
			r.call(n)
		case *ast.CompositeLit:
			r.literal(n)
		case *ast.BinaryExpr:
			if n.Op == token.EQL || n.Op == token.NEQ {
				r.compared(n.X, n.Y)
				r.compared(n.Y, n.X)
			}
		case *ast.SwitchStmt:
			for _, clause := range n.Body.List {
				r.compared(n.Tag, clause.(*ast.CaseClause).List...)
			}
		case *ast.IndexExpr: // `given[f.Name] = true`
			if name := r.libraryField(n.Index); name != "" {
				r.b.out.NameUses = append(r.b.out.NameUses, facts.NameUse{From: r.from, Callee: name, To: facts.None, On: facts.None,
					Pos: r.b.span(n.Pos(), n.End())})
			}
		case *ast.SelectorExpr:
			r.opened(n)
		case *ast.BasicLit:
			if text, ok := r.text(n); ok {
				r.mentioned(n, text)
			}
		case *ast.Ident:
			if c, ok := r.b.Info.Uses[n].(*types.Const); ok && c.Val().Kind() == constant.String {
				r.mentioned(n, constant.StringVal(c.Val()))
			}
			r.wholeMap(n)
		}
		r.stack = append(r.stack, n)
		return true
	})
}

// mentioned: the code has a constant that could be a name, and no NameUse tells about it.
func (r *nameReader) mentioned(e ast.Expr, text string) {
	above, _ := r.above(len(r.stack) - 1).(ast.Expr) // of x.Const
	m := facts.Mention{From: r.from, Name: text, Member: r.isMember(e)}
	if strings.HasPrefix(text, "-") && r.isCompared() {
		text = strings.TrimSuffix(strings.TrimLeft(text, "-"), "=")
		m.Name, m.Argument = text, true
	}
	if last := strings.LastIndexAny(text, ".-") == len(text)-1; last && !r.isAdded() {
		return // `strings.HasPrefix(key, "log.")` builds no name
	}
	if isName(text) && !r.named[e] && !r.named[above] && !r.b.mentioned[m] {
		r.b.mentioned[m] = true
		r.b.out.Mentions = append(r.b.out.Mentions, m)
	}
}

// isCompared: `arg == "--lang"`, `arg == "-v"` and `strings.HasPrefix(arg, "--lang=")` look through os.Args.
func (r *nameReader) isCompared() bool {
	switch up := r.above(len(r.stack) - 1).(type) {
	case *ast.BinaryExpr:
		return up.Op == token.EQL || up.Op == token.NEQ
	case *ast.CaseClause:
		return true
	case *ast.CallExpr:
		fn := r.b.callee(up)
		return fn != nil && fn.Pkg() != nil && (fn.Pkg().Path() == "strings" || fn.Pkg().Path() == "slices")
	}
	return false
}

// isAdded: `"log." + key`.
func (r *nameReader) isAdded() bool {
	at := len(r.stack) - 1
	if _, ok := r.above(at).(*ast.SelectorExpr); ok {
		at--
	}
	sum, ok := r.above(at).(*ast.BinaryExpr)
	return ok && sum.Op == token.ADD
}

// isMember: the constant is a key in `var known = map[string]bool{"x": true}`.
func (r *nameReader) isMember(e ast.Expr) bool {
	at := len(r.stack) - 1
	if sel, ok := r.above(at).(*ast.SelectorExpr); ok {
		e, at = sel, at-1
	}
	kv, ok := r.above(at).(*ast.KeyValueExpr)
	lit, isLit := r.above(at - 1).(*ast.CompositeLit)
	_, isVar := r.above(at - 2).(*ast.ValueSpec)
	return ok && isLit && isVar && at == 2 && kv.Key == e && isMap(r.b.Info.TypeOf(lit))
}

func isMap(t types.Type) bool {
	_, ok := t.Underlying().(*types.Map)
	return ok
}

// wholeMap notes a package variable with a map that the code uses other than as `known[x]`.
func (r *nameReader) wholeMap(id *ast.Ident) {
	v, ok := r.b.Info.Uses[id].(*types.Var)
	if !ok || !packageLevel(v) || !isMap(v.Type()) {
		return
	}
	var self ast.Expr = id
	at := len(r.stack) - 1
	if sel, ok := r.above(at).(*ast.SelectorExpr); ok {
		self, at = sel, at-1
	}
	if index, ok := r.above(at).(*ast.IndexExpr); ok && index.X == self {
		return
	}
	if k := r.b.key(r.b.symbol(v)); k != facts.None && !slices.Contains(r.b.out.WholeMaps, k) {
		r.b.out.WholeMaps = append(r.b.out.WholeMaps, k)
	}
}

// text is the value of a constant expression of a string type.
func (r *nameReader) text(e ast.Expr) (string, bool) {
	tv := r.b.Info.Types[e]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

// keepsNames: package flag is the only one of the standard library that asks for a value by the
// name it was declared with.
func (b *builder) keepsNames(pkg *types.Package) bool {
	if pkg == nil || b.Own(pkg) {
		return false
	}
	first, _, _ := strings.Cut(pkg.Path(), "/")
	return strings.Contains(first, ".") || pkg.Path() == "flag"
}

func (r *nameReader) call(call *ast.CallExpr) {
	fn := r.b.callee(call)
	if fn == nil || !r.b.keepsNames(fn.Pkg()) {
		return
	}
	params, variadic := fn.Signature().Params(), fn.Signature().Variadic() && !call.Ellipsis.IsValid()
	for i := range min(params.Len(), len(call.Args)) {
		t, args := params.At(i).Type(), call.Args[i:i+1]
		if list, ok := t.(*types.Slice); ok && variadic && i == params.Len()-1 {
			t, args = list.Elem(), call.Args[i:]
		}
		if !isString(t) {
			continue
		}
		n := facts.NameUse{From: r.from, Callee: fn.Origin().FullName(), To: facts.None, On: facts.None,
			Pos: r.b.span(args[0].Pos(), args[len(args)-1].End())}
		for _, arg := range args {
			if text, ok := r.text(arg); !ok {
				n.Every = r.isEvery(arg)
				n.Computed = n.Computed || !n.Every && r.computed(arg, 3) && !r.isForNil()
			} else if isName(text) {
				n.Names = append(n.Names, text)
				r.named[arg] = true
			} else {
				return
			}
		}
		if len(n.Names) > 0 {
			r.sink(&n, call)
			r.owner(&n, call)
			n.Kept = n.Kept || r.saysInert(call)
		}
		r.b.out.NameUses = append(r.b.out.NameUses, n)
		return
	}
}

// isForNil: `fs.Lookup(name) != nil` asks whether there is such a flag and not what it says.
func (r *nameReader) isForNil() bool {
	compare, ok := r.above(len(r.stack) - 1).(*ast.BinaryExpr)
	return ok && (r.b.Info.Types[compare.X].IsNil() || r.b.Info.Types[compare.Y].IsNil())
}

// owner finds x in `x.Flags().Bool("name", ...)`.
func (r *nameReader) owner(n *facts.NameUse, call *ast.CallExpr) {
	receiver := func(e ast.Expr) ast.Expr {
		if call, ok := e.(*ast.CallExpr); ok {
			if method, ok := call.Fun.(*ast.SelectorExpr); ok {
				return method.X
			}
		}
		return nil
	}
	set := receiver(call)
	id, ok := receiver(set).(*ast.Ident)
	if !ok {
		return
	}
	fn := r.b.callee(set.(*ast.CallExpr))
	if fn == nil {
		return
	}
	o := r.b.Info.Uses[id]
	n.On, n.Through = r.b.key(r.b.symbol(o)), fn.FullName()
	if r.locals(); n.On == facts.None && len(r.values[o]) == 1 { // built in this function
		if u, ok := r.values[o][0].(*ast.UnaryExpr); ok && u.Op == token.AND {
			n.On = r.from
		}
	}
}

// literal: &cli.StringFlag{Name: "x", Aliases: []string{"y"}, Destination: &o.x}.
func (r *nameReader) literal(lit *ast.CompositeLit) {
	named := namedOf(r.b.Info.TypeOf(lit))
	if named == nil || !r.b.keepsNames(named.Obj().Pkg()) {
		return
	}
	n := facts.NameUse{From: r.from, Callee: typeName(named), To: facts.None, On: facts.None, Unread: true}
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			return
		}
		switch key, _ := kv.Key.(*ast.Ident); {
		case key != nil && key.Name == "Name":
			text, ok := r.text(kv.Value)
			if !ok || !isName(text) {
				return
			}
			n.Names = append([]string{text}, n.Names...)
			n.Pos = r.b.span(kv.Value.Pos(), kv.Value.End())
			r.named[kv.Value] = true
		case key != nil && key.Name == "Aliases":
			list, ok := kv.Value.(*ast.CompositeLit)
			if !ok {
				return
			}
			for _, e := range list.Elts {
				text, _ := r.text(e)
				n.Names = append(n.Names, text)
				r.named[e] = true
			}
		default:
			r.fills(&n, kv.Value)
		}
	}
	if n.Pos.Line != 0 {
		n.Kept = n.Kept || r.saysInert(lit)
		r.b.out.NameUses = append(r.b.out.NameUses, n)
	}
}

// libraryField names a field that a library declares, as "flag.Flag.Name".
func (r *nameReader) libraryField(e ast.Expr) string {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	v, ok := r.b.Info.Uses[sel.Sel].(*types.Var)
	owner := namedOf(r.b.Info.TypeOf(sel.X))
	if !ok || !v.IsField() || owner == nil || !r.b.keepsNames(v.Pkg()) {
		return ""
	}
	return typeName(owner) + "." + v.Name()
}

// compared: `f.Name == "x"`.
func (r *nameReader) compared(field ast.Expr, with ...ast.Expr) {
	name := r.libraryField(field)
	if name == "" {
		return
	}
	n := facts.NameUse{From: r.from, Callee: name, To: facts.None, On: facts.None, Pos: r.b.span(field.Pos(), field.End())}
	for _, e := range with {
		if text, ok := r.text(e); ok {
			n.Names = append(n.Names, text)
		}
	}
	if len(n.Names) > 0 {
		r.b.out.NameUses = append(r.b.out.NameUses, n)
	}
}

// opened: `f.Value` in a function that gets f from elsewhere, such as the one that a flag set
// calls for each flag.
func (r *nameReader) opened(sel *ast.SelectorExpr) {
	id, ok := sel.X.(*ast.Ident)
	if !ok || sel.Sel.Name != "Value" {
		return
	}
	if method, ok := r.above(len(r.stack) - 1).(*ast.SelectorExpr); ok && (method.Sel.Name == "Type" || method.Sel.Name == "Set") {
		return
	}
	name := r.libraryField(sel)
	if r.locals(); name == "" || len(r.values[r.b.Info.Uses[id]]) > 0 {
		return
	}
	r.b.out.NameUses = append(r.b.out.NameUses, facts.NameUse{From: r.from, Callee: name, To: facts.None, On: facts.None,
		Pos: r.b.span(sel.Pos(), sel.End()), Computed: true})
}

// isEvery: the variable takes one after the other of the names that a function of a library lists.
func (r *nameReader) isEvery(e ast.Expr) bool {
	for range 3 { // `names := c.FlagNames()` may come first
		id, ok := e.(*ast.Ident)
		if !ok {
			break
		}
		r.locals()
		values := r.values[r.b.Info.Uses[id]]
		if len(values) != 1 {
			return false
		}
		e = values[0]
	}
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) > 0 {
		return false
	}
	_, isList := r.b.Info.TypeOf(call).Underlying().(*types.Slice)
	fn := r.b.callee(call)
	return isList && fn != nil && r.b.keepsNames(fn.Pkg())
}

// computed tells whether a name may come from anything but a constant of the project. It
// follows local variables.
func (r *nameReader) computed(e ast.Expr, depth int) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		r.locals()
		return depth == 0 || slices.ContainsFunc(r.values[r.b.Info.Uses[e]], func(v ast.Expr) bool {
			return r.b.Info.Types[v].Value == nil && r.computed(v, depth-1)
		})
	case *ast.SelectorExpr:
		o := r.b.Info.Uses[e.Sel]
		return o == nil || o.Pkg() == nil || !r.b.Own(o.Pkg())
	case *ast.IndexExpr:
		return r.computed(e.X, depth)
	case *ast.CompositeLit:
		return false
	}
	return true
}

// locals finds what the declaration does with its variables.
func (r *nameReader) locals() {
	if r.reads != nil {
		return
	}
	r.reads, r.values = map[types.Object]int{}, map[types.Object][]ast.Expr{}
	set := map[*ast.Ident]bool{} // where a variable only gets a value
	value := func(to, v ast.Expr) {
		if id, ok := to.(*ast.Ident); ok {
			o := r.b.Info.ObjectOf(id)
			r.values[o] = append(r.values[o], v)
			set[id] = true
			if from, ok := v.(*ast.Ident); ok && id.Name == "_" {
				set[from] = true
			}
		}
	}
	// Two flags may fill one variable, as -v and --verbose do.
	address := func(e ast.Expr) {
		if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
			if id, ok := u.X.(*ast.Ident); ok {
				set[id] = true
			}
		}
	}
	ast.Inspect(r.root, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i, to := range n.Lhs {
				value(to, n.Rhs[min(i, len(n.Rhs)-1)])
				if id, ok := to.(*ast.Ident); ok && n.Tok != token.ASSIGN && n.Tok != token.DEFINE {
					delete(set, id)
				}
			}
		case *ast.RangeStmt:
			if key, ok := n.Key.(*ast.Ident); !ok || key.Name != "_" { // `for _, q := range list` reads the list
				value(n.Key, n.X)
			}
			value(n.Value, n.X)
		case *ast.ValueSpec:
			for i, id := range n.Names {
				if len(n.Values) > 0 {
					value(id, n.Values[min(i, len(n.Values)-1)])
				}
			}
		case *ast.CallExpr:
			fn := r.b.callee(n)
			if fn != nil && r.b.keepsNames(fn.Pkg()) && slices.ContainsFunc(n.Args, func(e ast.Expr) bool {
				text, _ := r.text(e)
				return isName(text)
			}) {
				for _, arg := range n.Args {
					address(arg)
				}
			}
		case *ast.CompositeLit:
			if named := namedOf(r.b.Info.TypeOf(n)); named != nil && r.b.keepsNames(named.Obj().Pkg()) {
				for _, e := range n.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						address(kv.Value)
					}
				}
			}
		case *ast.Ident:
			if o := r.b.Info.Uses[n]; o != nil && !set[n] {
				r.reads[o]++
			}
		}
		return true
	})
}

// sink finds what becomes of the value that a call declares.
func (r *nameReader) sink(n *facts.NameUse, call *ast.CallExpr) {
	n.Unread = true
	pointers := false
	at := len(r.stack) - 1
	required := false
	for {
		for _, arg := range call.Args {
			if t := r.b.Info.TypeOf(arg); t != nil {
				_, isPointer := t.Underlying().(*types.Pointer)
				pointers = pointers || isPointer
			}
			r.fills(n, arg)
		}
		// In a chain such as `app.Flag("x", "").Default("1").Int()` the last call decides.
		sel, ok := r.above(at).(*ast.SelectorExpr)
		outer, isCall := r.above(at - 1).(*ast.CallExpr)
		if !ok || !isCall || outer.Fun != sel {
			break
		}
		required = required || sel.Sel.Name == "Required"
		call, at = outer, at-2
	}
	if required && canon(r.b.Info.TypeOf(call)) == "*bool" {
		n.Unread = false // to pass it is all it takes, and the library asks for that
		return
	}
	if tuple, ok := r.b.Info.TypeOf(call).(*types.Tuple); pointers || ok && tuple.Len() == 0 {
		return
	}
	// The value is what the call returns.
	var holders []ast.Expr
	switch p := r.above(at).(type) {
	case *ast.ExprStmt:
		return
	case *ast.AssignStmt:
		if len(p.Lhs) == len(p.Rhs) {
			holders = p.Lhs[slices.Index(p.Rhs, ast.Expr(call)):]
		}
	case *ast.ValueSpec:
		if len(p.Names) == len(p.Values) {
			holders = []ast.Expr{p.Names[slices.Index(p.Values, ast.Expr(call))]}
		}
	}
	if len(holders) == 0 {
		n.Unread = false
		return
	}
	r.held(n, holders[0])
}

func (r *nameReader) above(i int) ast.Node {
	if i < 0 || i >= len(r.stack) {
		return nil
	}
	return r.stack[i]
}

// fills looks at what stands beside the name: a pointer leads to whoever reads the value, and a
// function may do something with it.
func (r *nameReader) fills(n *facts.NameUse, arg ast.Expr) {
	if r.b.Info.Types[arg].Value != nil {
		return
	}
	if u, ok := arg.(*ast.UnaryExpr); ok && u.Op == token.AND {
		r.held(n, u.X)
		return
	}
	if t := r.b.Info.TypeOf(arg); t != nil {
		switch t.Underlying().(type) {
		case *types.Map, *types.Slice:
			if named := namedOf(t); named != nil && named.NumMethods() > 0 {
				r.held(n, arg) // a flag.Value that is a map, which nobody needs a pointer to
			}
			return
		case *types.Basic, *types.Array:
			return
		}
	}
	n.Unread = false
}

// held: the variable or field gets the value.
func (r *nameReader) held(n *facts.NameUse, holder ast.Expr) {
	switch e := holder.(type) {
	case *ast.Ident:
		if e.Name == "_" {
			return
		}
		o := r.b.Info.ObjectOf(e)
		if n.To = r.b.key(r.b.symbol(o)); n.To != facts.None {
			n.Unread = false
			return
		}
		r.locals()
		n.Unread = n.Unread && r.reads[o] == 0
		n.Kept = n.Kept || inertText.MatchString(r.says[r.s.line(o.Pos())-1])
	case *ast.SelectorExpr:
		n.To, n.Unread = r.b.key(r.b.symbol(r.b.Info.Uses[e.Sel])), false
	default:
		n.Unread = false
	}
}

var inertText = regexp.MustCompile(`(?i)\bdeprecated\b|\bno-?op\b|\b(has|have) no effect\b|\bdoes nothing\b|\bobsolete\b|\b(unused|ignored)\b[^.]{0,20}\.?$|\b(for|(back|for)wards?) compatibility\b|\bnot (yet )?(implemented|supported)\b|\(default(\)| and only\b| behaviou?r\)| mode\))|\baccepted\b[^.]{0,20}\b(ignored|for symmetry)\b|\balways does\b|\balways (on|runs?|enabled)\b|\breserved for\b`)

// saysInert tells whether the description or a comment admits that the setting does nothing.
func (r *nameReader) saysInert(n ast.Node) bool {
	return inertText.MatchString(r.says[r.s.line(n.Pos())-1]) || inertText.MatchString(r.says[r.s.line(n.End())]) ||
		contains(n, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok {
				return false
			}
			text, _ := r.text(lit)
			return inertText.MatchString(text)
		})
}
