package extract

import (
	"go/token"
	"slices"

	"golang.org/x/tools/go/ssa"
)

// triesOn tells whether the loop around a call makes it again after it has returned an error.
func triesOn(instr ssa.CallInstruction) bool {
	call, ok := instr.(*ssa.Call)
	if !ok {
		return false
	}
	asked := false
	for _, err := range errorsOf(call) {
		for _, r := range *err.Referrers() {
			cmp, ok := r.(*ssa.BinOp)
			if !ok || !isNil(cmp.Y) {
				continue
			}
			for _, r := range *cmp.Referrers() {
				cond, ok := r.(*ssa.If)
				if !ok {
					continue
				}
				asked = true
				failed := cond.Block().Succs[0]
				if cmp.Op == token.EQL {
					failed = cond.Block().Succs[1]
				}
				if reaches([]*ssa.BasicBlock{failed}, call.Block()) {
					return true
				}
			}
		}
	}
	return !asked
}

// errorsOf gives the errors among the results of a call.
func errorsOf(call *ssa.Call) []ssa.Value {
	if isError(call.Type()) {
		return []ssa.Value{call}
	}
	var out []ssa.Value
	for _, r := range *call.Referrers() {
		if v, ok := r.(*ssa.Extract); ok && isError(v.Type()) {
			out = append(out, v)
		}
	}
	return out
}

// reaches tells whether control can get from one of the blocks to another.
func reaches(from []*ssa.BasicBlock, to *ssa.BasicBlock) bool {
	seen := make([]bool, len(to.Parent().Blocks))
	stack := slices.Clone(from)
	for len(stack) > 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if b == to {
			return true
		}
		if !seen[b.Index] {
			seen[b.Index] = true
			stack = append(stack, b.Succs...)
		}
	}
	return false
}

// inLoops tells for each block of a function whether control can come back to it. Blocks that
// reach each other are a component of the graph, which Tarjan's algorithm finds in one pass.
func inLoops(f *ssa.Function) []bool {
	loops := make([]bool, len(f.Blocks))
	order, low := make([]int, len(f.Blocks)), make([]int, len(f.Blocks)) // from 1; 0 is not visited
	open := make([]bool, len(f.Blocks))
	var stack []*ssa.BasicBlock
	visited := 0
	var visit func(b *ssa.BasicBlock)
	visit = func(b *ssa.BasicBlock) {
		visited++
		order[b.Index], low[b.Index], open[b.Index] = visited, visited, true
		stack = append(stack, b)
		for _, next := range b.Succs {
			switch {
			case next == b:
				loops[b.Index] = true
			case order[next.Index] == 0:
				visit(next)
				low[b.Index] = min(low[b.Index], low[next.Index])
			case open[next.Index]:
				low[b.Index] = min(low[b.Index], order[next.Index])
			}
		}
		if low[b.Index] != order[b.Index] {
			return
		}
		at := len(stack) - 1
		for stack[at] != b {
			at--
		}
		for _, member := range stack[at:] {
			open[member.Index] = false
			loops[member.Index] = loops[member.Index] || len(stack)-at > 1
		}
		stack = stack[:at]
	}
	for _, b := range f.Blocks {
		if order[b.Index] == 0 {
			visit(b)
		}
	}
	return loops
}
