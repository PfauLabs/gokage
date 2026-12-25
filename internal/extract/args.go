package extract

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/ssa"

	"github.com/PfauLabs/gokage/internal/facts"
)

func params(sig *types.Signature) []facts.Param {
	var out []facts.Param
	for v := range sig.Params().Variables() {
		out = append(out, facts.Param{Name: v.Name(), Type: canon(v.Type())})
	}
	if sig.Variadic() {
		out[len(out)-1].Type = "..." + out[len(out)-1].Type[len("[]"):]
	}
	return out
}

// values says what a call passes to a function of the project.
func (p *procs) values(instr ssa.CallInstruction) []facts.Value {
	c := instr.Common()
	fn := c.Method
	if !c.IsInvoke() {
		if f := c.StaticCallee(); f != nil {
			fn, _ = f.Object().(*types.Func)
		}
	}
	if fn == nil || p.symbol(fn) == "" {
		return nil
	}
	// The receiver comes first, except for calls through interfaces and method values.
	receiver := len(c.Args) - fn.Signature().Params().Len()
	written := p.written[instr.Pos()]
	var out []facts.Value
	for i, arg := range c.Args[receiver:] {
		v := p.value(arg)
		if v == (facts.Value{}) {
			continue
		}
		if v.Kind == facts.Constant && written != nil && i < len(written.Args) {
			if code := p.literal(written.Args[i]); code != "" {
				v.Kind, v.Text = facts.Literal, code
			}
		}
		v.Index = int32(i)
		out = append(out, v)
	}
	return out
}

// value looks behind conversions. It knows nothing about most values.
func (p *procs) value(arg ssa.Value) facts.Value {
	var out facts.Value
	for {
		switch v := arg.(type) {
		case *ssa.MakeInterface:
			out.Type = canon(v.X.Type())
			arg = v.X
			continue
		case *ssa.ChangeInterface:
			arg = v.X
			continue
		case *ssa.ChangeType:
			arg = v.X
			continue
		case *ssa.Const:
			switch {
			case v.Value != nil:
				out.Kind, out.Text = facts.Constant, v.Value.ExactString()
			case v.IsNil():
				out.Kind, out.Text = facts.ZeroValue, "nil"
			default:
				out.Kind = facts.ZeroValue
			}
		case *ssa.Function:
			if o, ok := v.Object().(*types.Func); ok {
				out.Kind, out.Text = facts.Named, o.Origin().FullName()
			}
		case *ssa.UnOp:
			if g, ok := v.X.(*ssa.Global); ok && v.Op == token.MUL {
				out.Kind, out.Text = facts.Named, globalName(g)
			}
		case *ssa.Parameter:
			// The parameters of a function literal are not those of the function around it.
			if v.Parent().Object() != nil && paramIndex(v) >= 0 {
				out.Kind, out.Param = facts.Forwarded, paramIndex(v)
			}
		}
		return out
	}
}

// literal is the code of `"x"`, `-1` or `true`, "" for anything else.
func (p *procs) literal(e ast.Expr) string {
	e = ast.Unparen(e)
	inner := e
	if minus, ok := e.(*ast.UnaryExpr); ok {
		inner = minus.X
	}
	switch x := inner.(type) {
	case *ast.BasicLit:
	case *ast.Ident:
		if o := p.Info.Uses[x]; o == nil || o.Parent() != types.Universe {
			return ""
		}
	default:
		return ""
	}
	return types.ExprString(e)
}

// paramUses says what the code of a function does with its parameters.
func (b *builder) paramUses(f *ssa.Function, d *facts.Decl) {
	for _, v := range f.Params {
		i := paramIndex(v)
		if i < 0 {
			continue
		}
		d.Params[i].Checked = checked(v)
		if !types.IsInterface(v.Type()) {
			continue
		}
		seen := map[ssa.Value]bool{}
		var walk func(v ssa.Value)
		walk = func(v ssa.Value) {
			refs := v.Referrers()
			if seen[v] || refs == nil { // nobody lists the users of a package variable
				return
			}
			seen[v] = true
			for _, r := range *refs {
				switch r := r.(type) {
				case *ssa.ChangeInterface, *ssa.MakeInterface, *ssa.Phi, *ssa.Slice, *ssa.UnOp:
					walk(r.(ssa.Value))
				case *ssa.Store:
					switch at := r.Addr.(type) {
					case *ssa.Alloc:
						walk(at)
					case *ssa.IndexAddr:
						walk(at.X)
					case *ssa.FieldAddr: // a struct for the library, with the value inside
						walk(at.X)
					}
				case *ssa.MapUpdate:
					if r.Value == v {
						walk(r.Map)
					}
				case ssa.CallInstruction:
					if into := b.foreignCallee(r.Common()); into != "" && !slices.Contains(d.Params[i].Into, into) {
						d.Params[i].Into = append(d.Params[i].Into, into)
					}
				}
			}
		}
		walk(v)
	}
}

// checked tells whether code compares a value or its length with a constant, as in
// `if limit > 0`.
func checked(v ssa.Value) bool {
	for _, r := range *v.Referrers() {
		switch r := r.(type) {
		case *ssa.BinOp:
			_, left := r.X.(*ssa.Const)
			_, right := r.Y.(*ssa.Const)
			if types.Identical(r.Type().Underlying(), types.Typ[types.Bool]) && (left || right) {
				return true
			}
		case *ssa.Call:
			if fn, ok := r.Call.Value.(*ssa.Builtin); ok && fn.Name() == "len" && checked(r) {
				return true
			}
		}
	}
	return false
}

// constraints writes down the interfaces of the project among the type arguments of a generic
// function or type: they need the methods that the constraint asks for.
func (b *builder) constraints(o types.Object, args *types.TypeList) {
	var list *types.TypeParamList
	switch o := o.(type) {
	case *types.Func:
		list = o.Signature().TypeParams()
	case *types.TypeName:
		if named, ok := o.Type().(*types.Named); ok {
			list = named.Origin().TypeParams()
		}
	}
	for i := range min(list.Len(), args.Len()) {
		b.narrowing(args.At(i), list.At(i).Constraint())
	}
}

// narrowing: from stays assignable to the interface to only with the methods of that one.
func (b *builder) narrowing(from, to types.Type) {
	named := namedOf(from)
	target, ok := to.Underlying().(*types.Interface)
	if named == nil || !ok || target.NumMethods() == 0 {
		return
	}
	k := b.key(b.symbol(named.Obj()))
	if k == facts.None || !types.IsInterface(from) {
		return
	}
	n := facts.Narrowing{Iface: k}
	for m := range target.Methods() {
		n.Methods = append(n.Methods, b.signature(m))
	}
	b.out.Narrowings = append(b.out.Narrowings, n)
}

// opening writes down an interface value that becomes an any. An error does so to be printed,
// and prints its text and not its fields.
func (b *builder) opening(c *ssa.ChangeInterface) {
	named := namedOf(c.X.Type())
	if it, ok := c.Type().Underlying().(*types.Interface); !ok || it.NumMethods() > 0 || named == nil || named.Obj().Pkg() == nil {
		return
	}
	if name := typeName(named); !slices.Contains(b.out.Opened, name) {
		b.out.Opened = append(b.out.Opened, name)
	}
}
