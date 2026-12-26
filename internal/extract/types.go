package extract

import (
	"fmt"
	"go/ast"
	"go/types"
	"maps"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// container is a type made of another one: a pointer, slice, array, map or channel.
type container interface{ Elem() types.Type }

// types writes down the types that the files declare, with their method sets.
func (b *builder) types(sources []*source) {
	for _, s := range sources {
		for _, d := range s.ast.Decls {
			group, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range group.Specs {
				if spec, ok := spec.(*ast.TypeSpec); ok {
					if o, ok := b.Info.Defs[spec.Name].(*types.TypeName); ok && !o.IsAlias() {
						b.typeFacts(o)
					}
				}
			}
		}
	}
}

func (b *builder) typeFacts(o *types.TypeName) {
	symbol := b.symbol(o)
	if symbol == "" {
		return
	}
	key := b.key(symbol)
	if it, ok := o.Type().Underlying().(*types.Interface); ok {
		f := facts.Interface{Key: key, Constraint: !it.IsMethodSet()}
		for m := range it.Methods() {
			f.Methods = append(f.Methods, b.signature(m))
		}
		for t := range it.EmbeddedTypes() {
			if e := b.typeKey(namedOf(t)); e != facts.None {
				f.Embeds = append(f.Embeds, e)
			}
		}
		b.out.Interfaces = append(b.out.Interfaces, f)
		return
	}
	f := facts.Type{Key: key}
	set := types.NewMethodSet(types.NewPointer(o.Type()))
	for sel := range set.Methods() {
		if m, ok := sel.Obj().(*types.Func); ok {
			f.Methods = append(f.Methods, b.signature(m))
		}
	}
	b.reach(o.Type().Underlying(), func(named *types.Named) { f.Reach = append(f.Reach, b.typeKey(named)) })
	slices.Sort(f.Reach)
	f.Reach = slices.Compact(f.Reach)
	b.holds(o.Type().Underlying(), func(named *types.Named) { f.Holds = append(f.Holds, b.typeKey(named)) })
	slices.Sort(f.Holds)
	f.Holds = slices.Compact(f.Holds)
	f.Answers = b.answersTo(o.Type())
	b.out.Types = append(b.out.Types, f)
}

// answersTo lists the methods that the libraries of the embedded types ask for in an interface that the
// type satisfies.
func (b *builder) answersTo(t types.Type) []string {
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	var out []string
	for f := range st.Fields() {
		named := namedOf(f.Type())
		if !f.Embedded() || named == nil || named.Obj().Pkg() == nil || b.Own(named.Obj().Pkg()) || types.IsInterface(named) {
			continue
		}
		scope := named.Obj().Pkg().Scope()
		for _, name := range scope.Names() {
			o, ok := scope.Lookup(name).(*types.TypeName)
			if !ok || !o.Exported() {
				continue
			}
			it, ok := o.Type().Underlying().(*types.Interface)
			if !ok || it.NumMethods() == 0 || !it.IsMethodSet() || !types.Implements(types.NewPointer(t), it) {
				continue
			}
			for m := range it.Methods() {
				out = append(out, m.Name())
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (b *builder) signature(m *types.Func) facts.Signature {
	sig := m.Signature()
	return facts.Signature{
		Name: m.Name(), Type: canon(types.NewSignatureType(nil, nil, nil, sig.Params(), sig.Results(), sig.Variadic())),
		Params: sig.Params().Len(), Results: sig.Results().Len(), Decl: b.key(b.symbol(m)),
	}
}

// reach reports the types of the project that a value of type t holds directly: t itself, or
// what its fields, elements and type arguments are. It looks into types that a function
// declares for itself.
func (b *builder) reach(t types.Type, report func(*types.Named)) { b.within(t, true, report) }

// holds reports those that do not stand behind a pointer or a channel.
func (b *builder) holds(t types.Type, report func(*types.Named)) { b.within(t, false, report) }

func (b *builder) within(t types.Type, pointers bool, report func(*types.Named)) {
	local := map[*types.Named]bool{}
	var walk func(t types.Type)
	walk = func(t types.Type) {
		switch t := types.Unalias(t).(type) {
		case *types.Named:
			if t.Obj().Pkg() != nil && b.Own(t.Obj().Pkg()) {
				if packageLevel(t.Obj()) {
					report(t.Origin())
				} else if !local[t] {
					local[t] = true
					walk(t.Underlying())
				}
			}
			for arg := range t.TypeArgs().Types() {
				walk(arg)
			}
		case *types.Pointer:
			if pointers {
				walk(t.Elem())
			}
		case *types.Slice:
			walk(t.Elem())
		case *types.Array:
			walk(t.Elem())
		case *types.Chan:
			if pointers {
				walk(t.Elem())
			}
		case *types.Map:
			walk(t.Key())
			walk(t.Elem())
		case *types.Struct:
			for f := range t.Fields() {
				walk(f.Type())
			}
		}
	}
	walk(t)
}

// exposes lists the types of the project that a user of something of type t gets hold of.
func (b *builder) exposes(t types.Type) []facts.Key {
	found := map[facts.Key]bool{}
	seen := map[types.Type]bool{}
	var walk func(t types.Type)
	walk = func(t types.Type) {
		t = types.Unalias(t)
		if seen[t] {
			return
		}
		seen[t] = true
		switch t := t.(type) {
		case *types.Tuple:
			for v := range t.Variables() {
				walk(v.Type())
			}
		case *types.Signature:
			walk(t.Params())
			walk(t.Results())
		case *types.Interface:
			for m := range t.Methods() {
				walk(m.Signature())
			}
		case *types.Struct:
			for f := range t.Fields() {
				if f.Exported() || f.Embedded() {
					walk(f.Type())
				}
			}
		case *types.Map:
			walk(t.Key())
			walk(t.Elem())
		case container:
			walk(t.Elem())
		case *types.Named:
			if k := b.typeKey(t); k != facts.None {
				found[k] = true
			}
			for arg := range t.TypeArgs().Types() {
				walk(arg)
			}
		}
	}
	walk(t)
	return slices.Sorted(maps.Keys(found))
}

// asked writes down the methods of interface types that have no name at package level.
func (b *builder) asked(sources []*source) {
	for _, s := range sources {
		named := map[ast.Expr]bool{}
		for _, d := range s.ast.Decls {
			if d, ok := d.(*ast.GenDecl); ok {
				for _, spec := range d.Specs {
					if spec, ok := spec.(*ast.TypeSpec); ok {
						named[spec.Type] = true
					}
				}
			}
		}
		ast.Inspect(s.ast, func(n ast.Node) bool {
			it, ok := n.(*ast.InterfaceType)
			if !ok || named[it] {
				return true
			}
			if t, ok := b.Info.TypeOf(it).(*types.Interface); ok {
				var methods []facts.Signature
				for m := range t.Methods() {
					methods = append(methods, b.signature(m))
				}
				if len(methods) > 0 {
					b.out.Asked = append(b.out.Asked, methods)
				}
			}
			return true
		})
	}
}

// canon writes a type the same way however its source spells it: aliases are followed,
// parameter names left out and type parameters numbered.
func canon(t types.Type) string {
	var w strings.Builder
	(&canonWriter{w: &w}).write(t)
	return w.String()
}

type canonWriter struct {
	w *strings.Builder
}

func (c *canonWriter) write(t types.Type) {
	switch t := types.Unalias(t).(type) {
	case *types.Basic:
		c.w.WriteString(t.Name())
	case *types.Named:
		if pkg := t.Obj().Pkg(); pkg != nil {
			c.w.WriteString(pkg.Path() + ".")
		}
		c.w.WriteString(t.Obj().Name())
		if t.TypeArgs().Len() > 0 {
			c.w.WriteByte('[')
			for arg := range t.TypeArgs().Types() {
				c.write(arg)
				c.w.WriteByte(',')
			}
			c.w.WriteByte(']')
		}
	case *types.Pointer:
		c.w.WriteByte('*')
		c.write(t.Elem())
	case *types.Slice:
		c.w.WriteString("[]")
		c.write(t.Elem())
	case *types.Array:
		fmt.Fprintf(c.w, "[%d]", t.Len())
		c.write(t.Elem())
	case *types.Map:
		c.w.WriteString("map[")
		c.write(t.Key())
		c.w.WriteByte(']')
		c.write(t.Elem())
	case *types.Chan:
		c.w.WriteString([]string{"chan ", "chan<- ", "<-chan "}[t.Dir()])
		c.write(t.Elem())
	case *types.TypeParam:
		fmt.Fprintf(c.w, "$%d", t.Index())
	case *types.Signature:
		c.w.WriteString("func")
		if t.TypeParams().Len() > 0 {
			c.w.WriteByte('[')
			for p := range t.TypeParams().TypeParams() {
				c.write(p.Constraint())
				c.w.WriteByte(',')
			}
			c.w.WriteByte(']')
		}
		c.tuple(t.Params(), t.Variadic())
		c.tuple(t.Results(), false)
	case *types.Struct:
		c.w.WriteString("struct{")
		for i := range t.NumFields() {
			f := t.Field(i)
			if f.Embedded() {
				c.w.WriteByte('!')
			}
			c.w.WriteString(f.Name() + " ")
			c.write(f.Type())
			fmt.Fprintf(c.w, " %q;", t.Tag(i))
		}
		c.w.WriteByte('}')
	case *types.Interface:
		if t.Empty() {
			c.w.WriteString("any")
			return
		}
		c.w.WriteString("interface{")
		for m := range t.Methods() {
			c.w.WriteString(m.Name())
			sig := m.Signature()
			c.tuple(sig.Params(), sig.Variadic())
			c.tuple(sig.Results(), false)
			c.w.WriteByte(';')
		}
		if !t.IsMethodSet() {
			for e := range t.EmbeddedTypes() {
				c.write(e)
				c.w.WriteByte(';')
			}
		}
		c.w.WriteByte('}')
	case *types.Union:
		for term := range t.Terms() {
			if term.Tilde() {
				c.w.WriteByte('~')
			}
			c.write(term.Type())
			c.w.WriteByte('|')
		}
	default:
		c.w.WriteString(t.String())
	}
}

func (c *canonWriter) tuple(t *types.Tuple, variadic bool) {
	c.w.WriteByte('(')
	for i := range t.Len() {
		if variadic && i == t.Len()-1 {
			c.w.WriteString("...")
		}
		c.write(t.At(i).Type())
		c.w.WriteByte(',')
	}
	c.w.WriteByte(')')
}
