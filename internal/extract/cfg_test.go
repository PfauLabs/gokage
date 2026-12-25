package extract

import (
	"math/rand/v2"
	"slices"
	"testing"

	"golang.org/x/tools/go/ssa"
)

// TestInLoops compares the answer for random graphs with a search from each block.
func TestInLoops(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		f := &ssa.Function{}
		for i := range 1 + rnd.IntN(9) {
			f.Blocks = append(f.Blocks, &ssa.BasicBlock{Index: i})
		}
		for _, b := range f.Blocks {
			for range rnd.IntN(3) {
				b.Succs = append(b.Succs, f.Blocks[rnd.IntN(len(f.Blocks))])
			}
		}
		want := make([]bool, len(f.Blocks))
		for i, b := range f.Blocks {
			seen := map[*ssa.BasicBlock]bool{}
			for todo := slices.Clone(b.Succs); len(todo) > 0; {
				next := todo[0]
				todo = todo[1:]
				if !seen[next] {
					seen[next] = true
					todo = append(todo, next.Succs...)
				}
			}
			want[i] = seen[b]
		}
		if got := inLoops(f); !slices.Equal(got, want) {
			t.Fatalf("%v instead of %v", got, want)
		}
	}
}
