package extract

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/ssa"

	"github.com/PfauLabs/gokage/internal/facts"
)

// flow builds the SSA form of the package and writes down which concrete types become
// interface values. The SSA form is dropped with the builder.
func (b *builder) flow(sources []*source) (err error) {
	defer func() {
		// The SSA builder panics on code it does not expect. Its facts would be missing, and
		// with them the reason why some code is alive.
		if r := recover(); r != nil {
			err = fmt.Errorf("build SSA form: %v", r)
		}
	}()
	prog := ssa.NewProgram(b.Fset, ssa.BuilderMode(0))
	files, info := b.withoutC()
	b.createImports(prog, info)
	pkg := prog.CreatePackage(b.Types, files, info, false)
	pkg.Build()

	p := b.newProcs()
	var emitted []*ssa.Function
	decls := map[facts.Key]*facts.Decl{}
	for i := range b.out.Decls {
		decls[b.out.Decls[i].Key] = &b.out.Decls[i]
	}
	add := func(f *ssa.Function, from facts.Key) {
		if d := decls[from]; d != nil {
			b.paramUses(f, d)
		}
		b.conversions(f, from)
		p.number(f, from, -1)
		emitted = append(emitted, f)
	}
	for _, s := range sources {
		for _, d := range s.ast.Decls {
			from := facts.None
			if fn, ok := d.(*ast.FuncDecl); ok {
				o := b.Info.Defs[fn.Name].(*types.Func)
				from = b.key(b.symbol(o))
				if f := prog.FuncValue(o); f != nil {
					add(f, from)
				}
			}
			ast.Inspect(d, func(n ast.Node) bool {
				b.typeArguments(n, from)
				return true
			})
		}
	}
	if init := pkg.Func("init"); init != nil {
		add(init, facts.None)
	}
	for _, f := range emitted {
		p.calls(f)
	}
	p.errorFlow(sources, emitted)
	return nil
}

// createImports makes the SSA packages that this one imports. Given no files, CreatePackage would
// make a function for everything they declare. The builder only looks up what the code names, so
// they get a file that declares just that.
func (b *builder) createImports(prog *ssa.Program, info *types.Info) {
	defs := &types.Info{Defs: map[*ast.Ident]types.Object{}}
	files := map[*types.Package]*ast.File{}
	for _, pkg := range b.Types.Imports() {
		files[pkg] = &ast.File{}
	}
	seen := map[types.Object]bool{}
	for _, o := range info.Uses {
		file := files[o.Pkg()]
		if file == nil || seen[o] {
			continue
		}
		seen[o] = true
		id := ast.NewIdent(o.Name())
		switch o := o.(type) {
		case *types.Func:
			// Methods of generic types come as instances. Those of interfaces have no function.
			if recv := o.Signature().Recv(); recv != nil && types.IsInterface(recv.Type()) || o.Origin() != o && seen[o.Origin()] {
				continue
			}
			seen[o.Origin()] = true
			defs.Defs[id] = o.Origin()
			file.Decls = append(file.Decls, &ast.FuncDecl{Name: id})
		case *types.Var:
			if packageLevel(o) {
				defs.Defs[id] = o
				file.Decls = append(file.Decls, &ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{&ast.ValueSpec{Names: []*ast.Ident{id}}}})
			}
		}
	}
	for _, pkg := range b.Types.Imports() {
		prog.CreatePackage(pkg, []*ast.File{files[pkg]}, defs, true)
	}
}

// conversions covers a function and the closures in it.
func (b *builder) conversions(f *ssa.Function, from facts.Key) {
	for _, block := range f.Blocks {
		for _, instr := range block.Instrs {
			switch instr := instr.(type) {
			case *ssa.MakeInterface:
				b.conversion(instr, from, f)
			case *ssa.TypeAssert:
				b.assertion(instr, from, f)
			case *ssa.ChangeType:
				if types.IsInterface(instr.Type()) { // two interfaces with the same methods
					b.narrowing(instr.X.Type(), instr.Type())
				}
			case *ssa.ChangeInterface:
				b.narrowing(instr.X.Type(), instr.Type())
				b.opening(instr)
			}
		}
	}
	for _, inner := range f.AnonFuncs {
		b.conversions(inner, from)
	}
}

func (b *builder) conversion(mk *ssa.MakeInterface, from facts.Key, f *ssa.Function) {
	c := facts.Conversion{From: from, Interface: facts.None, Into: b.receiver(mk)}
	c.Taker, c.Param = b.taker(mk)
	if it, ok := mk.Type().Underlying().(*types.Interface); ok {
		c.Empty = it.NumMethods() == 0
	}
	if named := namedOf(mk.Type()); named != nil {
		c.Interface = b.typeKey(named)
		if c.Interface == facts.None && named.Obj().Pkg() != nil {
			c.Foreign = typeName(named)
		}
	}
	c.File = b.where(mk.Pos())
	if c.File < 0 { // an implicit conversion has no place of its own
		c.File = b.where(f.Pos())
	}
	if b.convert(mk.X.Type(), c) == 0 && c.Interface != facts.None {
		c.Type, c.Direct = facts.None, true
		b.out.Conversions = append(b.out.Conversions, c)
	}
}

// assertion: `x.(T)` compiles only as long as T has the methods of the type of x.
func (b *builder) assertion(a *ssa.TypeAssert, from facts.Key, f *ssa.Function) {
	iface, ok := a.X.Type().Underlying().(*types.Interface)
	if !ok || iface.NumMethods() == 0 || types.IsInterface(a.AssertedType) {
		return
	}
	c := facts.Conversion{From: from, Interface: b.typeKey(namedOf(a.X.Type())), Taker: facts.None}
	c.File = b.where(f.Pos())
	b.convert(a.AssertedType, c)
}

// convert adds c for every type of the project that a value of type t brings along, and
// counts them.
func (b *builder) convert(t types.Type, c facts.Conversion) int {
	before := len(b.out.Conversions)
	top := namedOf(t)
	_, c.Pointer = types.Unalias(t).(*types.Pointer)
	held := map[*types.Named]bool{}
	b.holds(t, func(named *types.Named) { held[named] = true })
	b.reach(t, func(named *types.Named) {
		c.Type, c.Direct, c.Behind = b.typeKey(named), named == top, !held[named]
		b.out.Conversions = append(b.out.Conversions, c)
	})
	return len(b.out.Conversions) - before
}

func (b *builder) where(p token.Pos) (file int32) {
	if s := b.files[b.Fset.File(p)]; p.IsValid() && s != nil {
		return s.index
	}
	return -1
}

// receiver names the foreign function that gets v as an argument, directly or in the slice of
// its variadic parameter.
func (b *builder) receiver(v ssa.Value) string {
	for range 4 {
		refs := v.Referrers()
		if refs == nil {
			return ""
		}
		var next ssa.Value
		for _, r := range *refs {
			switch r := r.(type) {
			case ssa.CallInstruction:
				return b.foreignCallee(r.Common())
			case *ssa.Store:
				if slot, ok := r.Addr.(*ssa.IndexAddr); ok && r.Val == v {
					next = slot.X
				}
			case *ssa.Slice:
				next = r
			}
		}
		if next == nil {
			return ""
		}
		v = next
		if alloc, ok := v.(*ssa.Alloc); ok {
			v = sliceOf(alloc)
		}
		if v == nil {
			return ""
		}
	}
	return ""
}

// taker finds the function of the workspace that gets v as an argument, and for which parameter.
func (b *builder) taker(v ssa.Value) (facts.Key, int32) {
	refs := v.Referrers()
	if refs == nil || len(*refs) != 1 {
		return facts.None, 0
	}
	call, ok := (*refs)[0].(ssa.CallInstruction)
	if !ok || call.Common().StaticCallee() == nil {
		return facts.None, 0
	}
	fn, ok := call.Common().StaticCallee().Object().(*types.Func)
	i := slices.Index(call.Common().Args, v)
	if !ok || i < 0 {
		return facts.None, 0
	}
	if fn.Signature().Recv() != nil {
		if i == 0 {
			return facts.None, 0 // `shape.Area(square{})` calls a method of the value
		}
		i--
	}
	return b.key(b.symbol(fn)), int32(i)
}

func sliceOf(a *ssa.Alloc) ssa.Value {
	for _, r := range *a.Referrers() {
		if s, ok := r.(*ssa.Slice); ok {
			return s
		}
	}
	return nil
}

func (b *builder) foreignCallee(call *ssa.CallCommon) string {
	var fn *types.Func
	if call.IsInvoke() {
		fn = call.Method
	} else if f := call.StaticCallee(); f != nil {
		fn, _ = f.Object().(*types.Func)
	}
	return b.foreignName(fn)
}

// foreignName is the full name of a function that is not from the project, or "".
func (b *builder) foreignName(fn *types.Func) string {
	if fn == nil || fn.Pkg() == nil || b.Own(fn.Pkg()) {
		return ""
	}
	return fn.Origin().FullName()
}

// typeArguments: the code of a generic function can do with T what its constraint allows, and
// convert it to any interface.
func (b *builder) typeArguments(n ast.Node, from facts.Key) {
	id, ok := n.(*ast.Ident)
	if !ok {
		return
	}
	inst, ok := b.Info.Instances[id]
	if !ok {
		return
	}
	b.constraints(b.Info.Uses[id], inst.TypeArgs)
	c := facts.Conversion{From: from, Interface: facts.None, Taker: facts.None, TypeArg: true}
	if o := b.Info.Uses[id]; o != nil && o.Pkg() != nil && !b.Own(o.Pkg()) {
		c.Into = o.Pkg().Path() + "." + o.Name()
	}
	c.File = b.where(id.Pos())
	for arg := range inst.TypeArgs.Types() {
		b.convert(arg, c)
	}
}
