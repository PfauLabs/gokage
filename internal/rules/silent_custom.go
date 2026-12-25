package rules

import (
	"slices"

	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// handling counts what the calls of one function do with its error.
type handling struct {
	// callers maps the functions that look at the error to their number of calls.
	callers       map[program.ID]int
	handled, lost int
}

// expected tells whether the project agrees that the error matters: at least two functions look
// at it and nobody else drops it, or nine of ten calls do and there are five of them.
func (h *handling) expected() bool {
	return h.lost == 1 && len(h.callers) >= 2 || h.handled >= 5 && h.handled >= 9*h.lost
}

// handlings finds out for the functions of the project whose error is dropped somewhere what
// production code does with it.
func (c *context) handlings() map[program.ID]*handling {
	out := map[program.ID]*handling{}
	lostIn := map[program.ID]map[program.ID]int{} // by function and caller
	for _, pkg := range c.Sorted() {
		if pkg.TestSupport {
			continue
		}
		for i := range pkg.Drops {
			d := &pkg.Drops[i]
			id := pkg.ID(d.Func)
			if id == program.None || !slices.Contains([]facts.DropKind{facts.Blank, facts.Partial, facts.Unchecked, facts.Skipped, facts.Spawned}, d.Kind) {
				continue
			}
			if out[id] == nil {
				out[id], lostIn[id] = &handling{callers: map[program.ID]int{}}, map[program.ID]int{}
			}
			out[id].lost++
			lostIn[id][pkg.ID(d.From)]++
		}
	}
	for id, h := range out {
		for _, i := range c.Symbols[id].In {
			r := &c.Refs[i]
			if r.Access != facts.Call || r.Test || r.Pkg.Files[r.File].Generated {
				continue
			}
			if lostIn[id][r.From] > 0 {
				lostIn[id][r.From]--
				continue
			}
			h.callers[r.From]++
			h.handled++
		}
	}
	return out
}

// habits names the library functions whose error a file drops in three places or more, by file
// and function. That is a decision, whether good or not.
func habits(pkg *program.Package) map[[2]string]bool {
	count := map[[2]string]int{}
	for i := range pkg.Drops {
		if d := &pkg.Drops[i]; d.Kind == facts.Blank && d.Func == facts.None && !d.Leaving {
			count[[2]string{pkg.Files[d.Pos.File].Path, d.Callee}]++
		}
	}
	out := map[[2]string]bool{}
	for key, n := range count {
		out[key] = n >= 3
	}
	return out
}
