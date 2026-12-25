package extract

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"

	"golang.org/x/tools/go/ssa"

	"github.com/PfauLabs/gokage/internal/facts"
)

// failures looks at the branches of f that run because an error is not nil, hand the error to a
// call and return it.
func (e *errorFacts) failures(f *ssa.Function, proc int32) {
	results := f.Signature.Results()
	if results.Len() == 0 || !types.Identical(results.At(results.Len()-1).Type(), errorType) {
		return
	}
	for _, b := range f.Blocks {
		cond, ok := b.Instrs[len(b.Instrs)-1].(*ssa.If)
		if !ok {
			continue
		}
		cmp, ok := cond.Cond.(*ssa.BinOp)
		if !ok || !isError(cmp.X.Type()) || !isNil(cmp.Y) {
			continue
		}
		start := b.Succs[0]
		if cmp.Op == token.EQL {
			start = b.Succs[1]
		}
		syntax := e.branches[cmp.Pos()]
		if syntax == nil || len(start.Preds) != 1 {
			continue
		}
		r := region{errorFacts: e, f: f, start: start, from: e.origins(cmp.X)}
		calls := r.getters()
		if len(calls) == 0 || !r.returnsIt() {
			continue
		}
		e.out.Errors.Failures = append(e.out.Errors.Failures, facts.Failure{Proc: proc, From: r.from, Calls: calls,
			Pos:       e.span(syntax.Pos(), syntax.Cond.End()),
			Code:      e.files[e.Fset.File(syntax.Pos())].code(syntax.Cond.Pos(), syntax.Cond.End()),
			Explained: e.commented(syntax, syntax), Without: goesWithout(syntax),
		})
	}
}

var without = regexp.MustCompile(`(?i)ignor|skip|continu|proceed|leaving|keeping|fall(ing|s)? ?back|falling through|best.effort|anyway|instead|assum|non-fatal|not fatal`)

// goesWithout: the message in the branch says that going on is meant, as in "using the
// defaults instead".
func goesWithout(branch *ast.IfStmt) bool {
	found := false
	ast.Inspect(branch, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && without.MatchString(lit.Value) {
			found = true
		}
		return !found
	})
	return found
}

// declOf gives the declaration that holds the code of a function, an empty one for the
// initializer of a package.
func declOf(f *ssa.Function) *ast.FuncDecl {
	for f.Parent() != nil {
		f = f.Parent()
	}
	if decl, ok := f.Syntax().(*ast.FuncDecl); ok {
		return decl
	}
	return &ast.FuncDecl{}
}

func isNil(v ssa.Value) bool {
	c, ok := v.(*ssa.Const)
	return ok && c.IsNil()
}

// region is the code that only runs when its first block does, because of an error.
type region struct {
	*errorFacts
	f     *ssa.Function
	start *ssa.BasicBlock
	from  []facts.Origin
}

func (r *region) holds(b *ssa.BasicBlock) bool { return r.start.Dominates(b) }

// same tells whether v is, wraps or shows the error of the region.
func (r *region) same(v ssa.Value) bool {
	return slices.ContainsFunc(r.origins(v), func(o facts.Origin) bool {
		return o.Kind != facts.NilError && slices.ContainsFunc(r.from, o.Same)
	})
}

// shows tells whether v holds the error of the region or its text.
func (r *region) shows(v ssa.Value) bool { return slices.ContainsFunc(carried(v, 0), r.same) }

// getters lists the calls in the region that get the error, apart from those that are a part of
// another one.
func (r *region) getters() []int32 {
	var out []int32
	for _, b := range r.f.Blocks {
		if !r.holds(b) {
			continue
		}
		for _, instr := range b.Instrs {
			call, ok := instr.(*ssa.Call)
			if !ok || len(*call.Referrers()) > 0 && !decides(call) {
				continue
			}
			if site, ok := r.sites[call]; ok && slices.ContainsFunc(call.Call.Args, r.shows) && r.returnsAfter(call) {
				out = append(out, site)
			}
		}
	}
	return out
}

// returnsAfter tells whether a way from a call leads to a return of the error. Between the two
// the variable may get another value: `log(err); err = nil`.
func (r *region) returnsAfter(call *ssa.Call) bool {
	return slices.ContainsFunc(r.f.Blocks, func(b *ssa.BasicBlock) bool {
		ret, ok := b.Instrs[len(b.Instrs)-1].(*ssa.Return)
		return ok && reaches([]*ssa.BasicBlock{call.Block()}, b) && r.arrives(call.Block(), ret.Results[len(ret.Results)-1], map[ssa.Value]bool{})
	})
}

// arrives tells whether a value can be the error on a way that comes from a block.
func (r *region) arrives(from *ssa.BasicBlock, v ssa.Value, seen map[ssa.Value]bool) bool {
	if seen[v] {
		return false
	}
	seen[v] = true
	switch v := v.(type) {
	case *ssa.Phi:
		for i, edge := range v.Edges {
			if reaches([]*ssa.BasicBlock{from}, v.Block().Preds[i]) && r.arrives(from, edge, seen) {
				return true
			}
		}
		return false
	case *ssa.UnOp: // a variable that a literal shares, or a named result
		if stored, open := lastStores(v, from); v.Op == token.MUL && !open {
			return slices.ContainsFunc(stored, func(s ssa.Value) bool { return r.arrives(from, s, seen) })
		}
	}
	return r.same(v)
}

// lastStores finds the values that a load may see on the ways from a block. open: one of them
// stores nothing.
func lastStores(load *ssa.UnOp, from *ssa.BasicBlock) (stored []ssa.Value, open bool) {
	seen := map[*ssa.BasicBlock]bool{}
	var back func(b *ssa.BasicBlock, before int)
	back = func(b *ssa.BasicBlock, before int) {
		for _, instr := range slices.Backward(b.Instrs[:before]) {
			if s, ok := instr.(*ssa.Store); ok && s.Addr == load.X {
				stored = append(stored, s.Val)
				return
			}
		}
		open = open || b == from || len(b.Preds) == 0
		for _, p := range b.Preds {
			if b != from && !seen[p] && reaches([]*ssa.BasicBlock{from}, p) {
				seen[p] = true
				back(p, len(p.Instrs))
			}
		}
	}
	back(load.Block(), slices.Index(load.Block().Instrs, ssa.Instruction(load)))
	return stored, open
}

// decides tells whether the result of a call is used as a condition.
func decides(call *ssa.Call) bool {
	return slices.ContainsFunc(*call.Referrers(), func(i ssa.Instruction) bool {
		_, ok := i.(*ssa.If)
		return ok
	})
}

// returnsIt tells whether every way out of the region returns the error.
func (r *region) returnsIt() bool {
	returned := false
	for _, b := range r.f.Blocks {
		if !r.holds(b) {
			continue
		}
		if ret, ok := b.Instrs[len(b.Instrs)-1].(*ssa.Return); ok {
			if !r.same(ret.Results[len(ret.Results)-1]) {
				return false
			}
			returned = true
		}
		if slices.ContainsFunc(b.Succs, func(next *ssa.BasicBlock) bool { return !r.holds(next) }) {
			return false
		}
	}
	return returned
}
