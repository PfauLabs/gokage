package rules

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
)

const (
	minBlockSize, minBlockLines = 70, 7
	// A smaller block has to save some lines, and to be a function that gives one thing back.
	minSmallSize, minSmallSaved = 50, 12
	maxSmallBack                = 1
	// maxFlow bounds what a shared block gets from the code around it and gives back. A block of
	// minLongLines is worth a struct for them.
	maxFlow      = 6
	maxBack      = 3
	minLongLines = 30
)

// span is a run of statements in one list, from start up to end.
type span struct{ start, end int }

func (s span) overlaps(o span) bool { return s.start < o.end && o.start < s.end }

type block struct {
	*code
	span
}

type blockGroup struct {
	blocks []block
	size   int
	hash   uint64
}

// blocks finds statements in a row that occur in several places. The groups that save the most
// come first, and code is reported once.
func (r *repeats) blocks() []*diag.Finding {
	// Small blocks come last, because parts of a large one may occur in more places.
	return append(r.blocksFrom(minBlockSize), r.blocksFrom(minSmallSize)...)
}

func (r *repeats) blocksFrom(least int) []*diag.Finding {
	starts := map[uint64][]block{}
	for _, f := range r.codes {
		for i := range f.Body.Stmts {
			if s, hash := f.run(i, least); s.end > 0 {
				starts[hash] = append(starts[hash], block{f, s})
			}
		}
	}
	var groups []*blockGroup
	for hash, blocks := range starts {
		if blocks = r.matching(blocks); len(blocks) > 1 {
			groups = append(groups, &blockGroup{blocks, blocks[0].total(), hash})
		}
	}
	slices.SortFunc(groups, func(a, b *blockGroup) int {
		return cmp.Or(cmp.Compare(b.size*(len(b.blocks)-1), a.size*(len(a.blocks)-1)), cmp.Compare(a.hash, b.hash))
	})
	var out []*diag.Finding
	for _, g := range groups {
		g.blocks = slices.DeleteFunc(g.blocks, func(b block) bool { return slices.ContainsFunc(r.taken[b.ID], b.overlaps) })
		if len(g.blocks) < 2 {
			continue
		}
		if f := r.shared(g, least); f != nil {
			out = append(out, f)
			for _, b := range g.blocks {
				r.take(b.ID, b.span)
			}
		}
	}
	return out
}

// run is the shortest run of statements from i on that is large enough, with a hash of it.
func (f *code) run(i, least int) (span, uint64) {
	size, hash := 0, uint64(hashStart)
	for j := i; j < f.list[i]; j = f.after(j) {
		hash = mix(hash, f.deep[j])
		if size += f.size[j]; size >= least {
			return span{i, f.after(j)}, hash
		}
	}
	return span{}, 0
}

// total is the size of a block.
func (b block) total() int {
	size := 0
	for i := b.start; i < b.end; i = b.after(i) {
		size += b.size[i]
	}
	return size
}

// matching keeps the blocks that use their variables like the first one, and makes them longer
// as far as all of them go on in the same way.
func (r *repeats) matching(blocks []block) []block {
	alike := func(blocks []block) []block {
		var kept []block
		for _, b := range blocks {
			if !slices.ContainsFunc(kept, func(k block) bool { return k.code == b.code && k.overlaps(b.span) }) &&
				(len(kept) == 0 || !r.apart(kept[0].code, b.code) && r.samePlaces(kept[0], b)) {
				kept = append(kept, b)
			}
		}
		return kept
	}
	blocks = alike(blocks)
	for len(blocks) > 1 {
		longer := slices.Clone(blocks)
		for i := range longer {
			b := &longer[i]
			if b.end >= b.list[b.start] {
				return blocks
			}
			b.end = b.after(b.end)
		}
		if len(alike(longer)) < len(blocks) {
			return blocks
		}
		blocks = longer
	}
	return blocks
}

// samePlaces compares two blocks with the same shapes name by name. They may call copies of the
// same helper.
func (r *repeats) samePlaces(a, b block) bool {
	if a.end-a.start != b.end-b.start {
		return false
	}
	pairs := &pairing{f: a.code, g: b.code, to: map[int32]int32{}, from: map[int32]int32{}}
	for i := range a.end - a.start {
		x, y := &a.Body.Stmts[a.start+i], &b.Body.Stmts[b.start+i]
		if a.Pkg.Shapes[x.Shape] != b.Pkg.Shapes[y.Shape] {
			return false
		}
	}
	from := b.leaves[b.start]
	for i, l := range a.Body.Leaves[a.leaves[a.start]:a.leaves[a.end]] {
		m := b.Body.Leaves[from+i]
		// The variable of a type switch has no type of its own, and another one in each case.
		if l < 0 && l == m && a.code == b.code && a.Pkg.Atoms[a.Body.Locals[-1-l].Type] == "" {
			return false
		}
		if (l < 0) != (m < 0) || l >= 0 && !r.sameAtom(a.leaf(l), b.leaf(m)) || l < 0 && !pairs.add(-1-l, -1-m) {
			return false
		}
	}
	return true
}

func (r *repeats) sameAtom(a, b string) bool {
	if a == b {
		return true
	}
	if kindOf(a) != "func" || kindOf(b) != "func" {
		return false
	}
	x, y := r.function(a), r.function(b)
	return x != nil && y != nil && bodyKey(x) == bodyKey(y)
}

// helpers lists the functions that a block calls where another one calls a copy.
func (r *repeats) helpers(a, b block) []string {
	var out []string
	from := b.leaves[b.start]
	for i, l := range a.Body.Leaves[a.leaves[a.start]:a.leaves[a.end]] {
		if l >= 0 && a.leaf(l) != b.leaf(b.Body.Leaves[from+i]) {
			out = append(out, "`"+r.Display(r.function(a.leaf(l)).ID)+"`")
		}
	}
	return out
}

// flow lists the variables that a block gets from the code around it, and those that it changes
// for that code. Whoever writes the function makes the errors anew.
func (b block) flow() (in, out []int32) {
	first, last := map[int32]int{}, map[int32]int{}
	for i := range b.Body.Params {
		first[i] = -1
	}
	from, to := b.leaves[b.start], b.leaves[b.end]
	var used []int32
	for i, leaf := range b.Body.Leaves {
		v := -1 - leaf
		if leaf >= 0 || b.Pkg.Atoms[b.Body.Locals[v].Type] == "error" {
			continue
		}
		if _, known := first[v]; !known {
			first[v] = i
		}
		last[v] = i
		if from <= i && i < to && !slices.Contains(used, v) {
			used = append(used, v)
		}
	}
	for _, v := range used {
		if first[v] < from {
			in = append(in, v)
		}
		set := slices.ContainsFunc(b.Body.Stmts[b.start:b.end], func(s facts.Stmt) bool { return slices.Contains(s.Sets, v) })
		if last[v] >= to && (set || first[v] >= from) {
			out = append(out, v)
		}
	}
	return in, out
}

// exits tells whether a statement inside does this to the code around the block.
func (b block) exits(exit facts.Exit) bool {
	return slices.ContainsFunc(b.Body.Stmts[b.start:b.end], func(s facts.Stmt) bool {
		return s.Exit == exit && int(s.Ends) <= b.start
	})
}

// checksError tells whether a block begins with the `if err != nil` of the statement before it.
func (b block) checksError() bool {
	i := b.start
	if i == b.end || b.Body.Stmts[i].Inner == 0 {
		return false
	}
	found := false
	for _, leaf := range b.Body.Leaves[b.leaves[i]:b.leaves[i+1]] {
		if leaf >= 0 {
			continue
		}
		if b.Pkg.Atoms[b.Body.Locals[-1-leaf].Type] != "error" {
			return false
		}
		found = true
	}
	return found
}

// last is the index of the last statement in the list.
func (b block) last() int {
	i := b.start
	for b.after(i) < b.end {
		i = b.after(i)
	}
	return i
}

// endsWithMore tells whether a block can do without its last statement, which prepares what
// comes after it: it locks a mutex, or makes a variable that only the code below uses, without
// taking the place of others.
func (b block) endsWithMore(least int) bool {
	shorter := b
	shorter.end = b.last()
	if b.Body.Stmts[shorter.end].Inner > 0 || shorter.total() < least {
		return false
	}
	leaves := b.Body.Leaves[b.leaves[shorter.end]:b.leaves[b.end]]
	if slices.ContainsFunc(leaves, func(l int32) bool {
		return l >= 0 && (strings.HasSuffix(b.Pkg.Atoms[l], "Mutex).Lock") || strings.HasSuffix(b.Pkg.Atoms[l], "Mutex).RLock"))
	}) {
		return true
	}
	_, out := b.flow()
	if _, before := shorter.flow(); len(before) >= len(out) {
		return false
	}
	return slices.ContainsFunc(out, func(v int32) bool {
		return !slices.Contains(b.Body.Leaves[:b.leaves[shorter.end]], -1-v) && v >= b.Body.Params
	})
}

// lines counts from the first line of a block to its last one.
func (b block) lines() (first, last int32) {
	first = b.Body.Stmts[b.start].Line
	for _, s := range b.Body.Stmts[b.start:b.end] {
		last = max(last, s.ToLine)
	}
	return first, last
}

// branches: a list of calls is a table, however long it is.
func (b block) branches() bool {
	return slices.ContainsFunc(b.Body.Stmts[b.start:b.end], func(s facts.Stmt) bool { return s.Inner > 0 })
}

func (r *repeats) shared(g *blockGroup, least int) *diag.Finding {
	slices.SortFunc(g.blocks, func(a, b block) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.start, b.start)) })
	_, hash := newCode(g.blocks[0].Symbol, hashes(g.blocks[0].Pkg.Atoms)).run(g.blocks[0].start, least) // by name, so that a change of a helper is none of the finding
	for g.blocks[0].checksError() {
		for i := range g.blocks {
			g.blocks[i].start = g.blocks[i].after(g.blocks[i].start)
		}
	}
	if g.blocks[0].total() < least {
		return nil // it was hardly more than what the code does with an error
	}
	for g.blocks[0].endsWithMore(least) {
		for i := range g.blocks {
			g.blocks[i].end = g.blocks[i].last()
		}
	}
	first := g.blocks[0]
	if first.total() < least {
		return nil
	}
	from, to := first.lines()
	in, out := first.flow()
	lines := int(to - from + 1)
	if least < minBlockSize && (lines*(len(g.blocks)-1) < minSmallSaved || len(out) > maxSmallBack) {
		return nil
	}
	needsStruct := len(in)+len(out) > maxFlow || len(out) > maxBack
	if least == minBlockSize && lines < minBlockLines || !first.branches() || needsStruct && lines < minLongLines ||
		first.exits(facts.Jumps) || first.exits(facts.Defers) {
		return nil
	}
	f := &diag.Finding{At: first.at()}
	var names, keys, paths, helpers []string
	for i, b := range g.blocks {
		name := "`" + r.Display(b.ID) + "`"
		names, keys, paths = append(names, name), append(keys, b.Name), append(paths, b.Pkg.Path)
		start, end := b.lines()
		place := fmt.Sprintf("lines %d to %d of %s", start, end, name)
		if i == 0 {
			f.Evidence = append(f.Evidence, "here: "+place)
			continue
		}
		helpers = append(helpers, r.helpers(first, b)...)
		at := b.at()
		f.Evidence = append(f.Evidence, fmt.Sprintf("%s:%d:%d: %s", at.File, at.Line, at.Column, place))
		f.Declared = append(f.Declared, at)
	}
	f.Key = fmt.Sprintf("%s %x", strings.Join(keys, ","), hash)
	names = slices.Compact(names)
	f.Message = fmt.Sprintf("%s repeat the same %d lines", listed(names), to-from+1)
	if len(names) == 1 {
		f.Message = fmt.Sprintf("%s has the same %d lines %d times", names[0], to-from+1, len(g.blocks))
	}
	f.Fix = "move the lines into a function" + strings.TrimPrefix(r.where(paths), ",")
	var flow []string
	if len(in) > 0 {
		flow = append(flow, " takes "+first.names(in))
	}
	if len(out) > 0 {
		flow = append(flow, " returns "+first.names(out))
	}
	if len(flow) > 0 {
		f.Fix += " that" + strings.Join(flow, " and")
	}
	if needsStruct {
		f.Fix += ", with a struct for so many values"
	}
	f.Fix += ", and call it from each place"
	if helpers = sortedSet(helpers); len(helpers) > 0 {
		f.Fix += "; do the same with the copies of " + listed(helpers)
	}
	if first.exits(facts.Returns) {
		f.Fix += "; its result has to say when the caller returns"
	}
	f.LegitIf = "the places are about to go different ways, so that a shared function would need a switch for each caller"
	return f
}

func (b block) names(locals []int32) string {
	names := make([]string, len(locals))
	for i, v := range locals {
		names[i] = "`" + b.leaf(-1-v) + "`"
	}
	return listed(names)
}

func (b block) at() diag.Location {
	s := b.Body.Stmts[b.start]
	return diag.Location{File: b.File.Path, Line: int(s.Line), Column: int(s.Column), EndLine: int(s.Line), EndColumn: int(s.EndColumn)}
}
