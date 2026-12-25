package extract

import (
	"fmt"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/ssa"

	"github.com/PfauLabs/gokage/internal/facts"
)

// procs numbers the functions with bodies and writes down their calls.
type procs struct {
	*builder
	index map[*ssa.Function]int32
	slots map[string]int32
	// bound maps the variables that a function literal captures to their values outside.
	bound map[*ssa.FreeVar]ssa.Value
	// sites finds the place of a call in the facts.
	sites map[ssa.Instruction]int32
}

func (b *builder) newProcs() *procs {
	return &procs{builder: b, index: map[*ssa.Function]int32{}, slots: map[string]int32{},
		bound: map[*ssa.FreeVar]ssa.Value{}, sites: map[ssa.Instruction]int32{}}
}

// number gives f and the function literals in it their place in the facts.
func (p *procs) number(f *ssa.Function, from facts.Key, outer int32) {
	i := int32(len(p.out.Procs))
	p.index[f] = i
	proc := facts.Proc{Func: from, Outer: outer, GivesUp: givesUp(f), Tests: takesHandle(f), Unseen: len(f.Blocks) == 0}
	proc.File = p.where(f.Pos())
	p.out.Procs = append(p.out.Procs, proc)
	for _, inner := range f.AnonFuncs {
		p.number(inner, from, i)
	}
	for _, block := range f.Blocks {
		for _, instr := range block.Instrs {
			if mk, ok := instr.(*ssa.MakeClosure); ok {
				for n, v := range mk.Fn.(*ssa.Function).FreeVars {
					p.bound[v] = mk.Bindings[n]
				}
			}
		}
	}
}

func isNamed(t types.Type, pkg, name string) bool {
	n := namedOf(t)
	return n != nil && n.Obj().Name() == name && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == pkg
}

// calls writes down what f does. All procs must have numbers.
func (p *procs) calls(f *ssa.Function) {
	for _, block := range f.Blocks {
		loop := reaches(block.Succs, block)
		for _, instr := range block.Instrs {
			switch instr := instr.(type) {
			case ssa.CallInstruction:
				p.call(f, instr, loop)
			case *ssa.Store:
				p.stored(instr)
			case *ssa.Return:
				p.returned(f, instr)
			}
		}
	}
	for _, inner := range f.AnonFuncs {
		p.calls(inner)
	}
}

func calledName(c *ssa.CallCommon) string {
	if c.IsInvoke() {
		return c.Method.FullName()
	}
	if _, bound := c.Value.(*ssa.MakeClosure); bound {
		return "" // `f := x.Method; f()` calls the method without its receiver among the arguments
	}
	if f := c.StaticCallee(); f != nil {
		if o, ok := f.Object().(*types.Func); ok {
			return o.Origin().FullName()
		}
	}
	return ""
}

func (p *procs) place(site *facts.Site, pos token.Pos) {
	site.File = p.where(pos)
	if s := p.files[p.Fset.File(pos)]; pos.IsValid() && s != nil {
		site.Line, site.Column = s.place(pos)
	}
}

func (b *builder) foreignIndex(name string) int32 {
	i, ok := b.foreign[name]
	if !ok {
		i = int32(len(b.out.Foreign))
		b.foreign[name] = i
		b.out.Foreign = append(b.out.Foreign, name)
	}
	return i
}

func (p *procs) call(f *ssa.Function, instr ssa.CallInstruction, loop bool) {
	c := instr.Common()
	if _, ok := c.Value.(*ssa.Builtin); ok {
		return
	}
	site := facts.Site{Proc: p.index[f], Loop: loop, TriesOn: loop && triesOn(instr), Tests: handsTest(c)}
	if c.IsInvoke() {
		site.Targets = []facts.Target{p.declared(c.Method, true)}
	} else {
		site.Targets = p.sources(c.Value)
	}
	for i, arg := range c.Args {
		if _, ok := arg.Type().Underlying().(*types.Signature); ok {
			if from := p.sources(arg); len(from) > 0 {
				site.Args = append(site.Args, facts.Argument{Index: int32(i), Targets: from})
				if name := p.slotOf("param", c.StaticCallee(), i); name != "" {
					p.flow(name, from)
				}
			}
		}
	}
	if len(site.Targets) == 0 && len(site.Args) == 0 && !site.Tests {
		return
	}
	site.Values = p.values(instr)
	p.place(&site, instr.Pos())
	p.sites[instr] = int32(len(p.out.Sites))
	p.out.Sites = append(p.out.Sites, site)
}

// slotOf names the place that function values go through on their way into or out of a function
// of ours: kind is "param" or "result". Other functions have none, "".
func (p *procs) slotOf(kind string, f *ssa.Function, i int) string {
	if f == nil {
		return ""
	}
	symbol := p.symbol(f.Object())
	if symbol == "" {
		return ""
	}
	return fmt.Sprintf("%s %s %d", kind, symbol, i)
}

func (p *procs) flow(slot string, from []facts.Target) {
	if len(from) > 0 {
		p.out.Flows = append(p.out.Flows, facts.Flow{Slot: p.slot(slot), From: from})
	}
}

func (p *procs) slot(name string) int32 {
	i, ok := p.slots[name]
	if !ok {
		i = int32(len(p.out.Slots))
		p.slots[name] = i
		p.out.Slots = append(p.out.Slots, name)
	}
	return i
}

func (p *procs) stored(s *ssa.Store) {
	if _, ok := s.Val.Type().Underlying().(*types.Signature); ok {
		if slot := p.holder(s.Addr); slot != "" {
			p.flow(slot, p.sources(s.Val))
		}
	}
}

func (p *procs) returned(f *ssa.Function, r *ssa.Return) {
	for i, v := range r.Results {
		if _, ok := v.Type().Underlying().(*types.Signature); ok {
			if name := p.slotOf("result", f, i); name != "" {
				p.flow(name, p.sources(v))
			}
		}
	}
}

// holder names the field, variable or element that an address stands for.
func (p *procs) holder(addr ssa.Value) string {
	switch a := addr.(type) {
	case *ssa.Global:
		if symbol := p.symbol(a.Object()); symbol != "" {
			return "var " + symbol
		}
	case *ssa.FieldAddr:
		if st, ok := structOf(a.X.Type()); ok {
			if symbol := p.symbol(st.Field(a.Field)); symbol != "" {
				return "field " + symbol
			}
		}
	case *ssa.IndexAddr: // all elements of a slice share a place
		if load, ok := a.X.(*ssa.UnOp); ok && load.Op == token.MUL {
			return p.holder(load.X)
		}
	}
	return ""
}

// sources finds the functions that a function value may be, as far as this package shows.
func (p *procs) sources(v ssa.Value) []facts.Target {
	seen := map[ssa.Value]bool{}
	var out []facts.Target
	add := func(t facts.Target) {
		if t != (facts.Target{}) && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	slot := func(name string) {
		if name != "" {
			add(facts.Target{Slot: p.slot(name) + 1})
		}
	}
	var walk func(v ssa.Value)
	walk = func(v ssa.Value) {
		if v == nil || seen[v] {
			return
		}
		seen[v] = true
		switch v := v.(type) {
		case *ssa.Function:
			add(p.function(v))
		case *ssa.MakeClosure:
			add(p.function(v.Fn.(*ssa.Function)))
		case *ssa.ChangeType:
			walk(v.X)
		case *ssa.Phi:
			for _, e := range v.Edges {
				walk(e)
			}
		case *ssa.FreeVar:
			walk(p.bound[v])
		case *ssa.Parameter:
			slot(p.slotOf("param", v.Parent(), slices.Index(v.Parent().Params, v)))
		case *ssa.Call:
			slot(p.slotOf("result", v.Call.StaticCallee(), 0))
		case *ssa.Extract:
			if call, ok := v.Tuple.(*ssa.Call); ok {
				slot(p.slotOf("result", call.Call.StaticCallee(), v.Index))
			}
		case *ssa.Field:
			if st, ok := structOf(v.X.Type()); ok {
				if symbol := p.symbol(st.Field(v.Field)); symbol != "" {
					slot("field " + symbol)
				}
			}
		case *ssa.Lookup: // the values of a map share the place of the map
			walk(v.X)
		case *ssa.UnOp:
			if v.Op != token.MUL {
				return
			}
			if name := p.holder(v.X); name != "" {
				slot(name)
				return
			}
			for _, stored := range storesTo(v.X, p.bound) {
				walk(stored)
			}
		}
	}
	walk(v)
	return out
}

// storesTo finds the values stored in a local variable, also by the literals that capture it.
func storesTo(addr ssa.Value, bound map[*ssa.FreeVar]ssa.Value) []ssa.Value {
	for range 8 {
		free, ok := addr.(*ssa.FreeVar)
		if !ok {
			break
		}
		addr = bound[free]
	}
	alloc, ok := addr.(*ssa.Alloc)
	if !ok {
		return nil
	}
	var out []ssa.Value
	for _, r := range *alloc.Referrers() {
		if s, ok := r.(*ssa.Store); ok && s.Addr == alloc {
			out = append(out, s.Val)
		}
	}
	return out
}

// function gives the target for a function of the SSA form: a literal, a declared function,
// or a wrapper that stands for a method value.
func (p *procs) function(f *ssa.Function) facts.Target {
	if i, ok := p.index[f]; ok && f.Parent() != nil {
		return facts.Target{Proc: i + 1}
	}
	if o, ok := f.Object().(*types.Func); ok {
		return p.declared(o, false)
	}
	return facts.Target{}
}

func (p *procs) declared(fn *types.Func, invoked bool) facts.Target {
	fn = fn.Origin()
	if symbol := p.symbol(fn); symbol != "" {
		if recv := fn.Signature().Recv(); invoked || recv != nil && types.IsInterface(recv.Type()) {
			return facts.Target{Method: p.key(symbol) + 1}
		}
		return facts.Target{Func: p.key(symbol) + 1}
	}
	if fn.Pkg() == nil {
		return facts.Target{Foreign: p.foreignIndex(strings.TrimPrefix(fn.FullName(), "_.")) + 1} // error.Error
	}
	if p.Own(fn.Pkg()) {
		return facts.Target{} // a method of an interface literal
	}
	return facts.Target{Foreign: p.foreignIndex(fn.FullName()) + 1}
}
