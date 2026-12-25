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
	seen := map[*ssa.BasicBlock]bool{}
	stack := slices.Clone(from)
	for len(stack) > 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if b == to {
			return true
		}
		if !seen[b] {
			seen[b] = true
			stack = append(stack, b.Succs...)
		}
	}
	return false
}
