package rules

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

const (
	// A shared function has to be worth a name and its parameters. The more it takes, the more
	// code it must save. Of 47 judged pairs and groups that were smaller, 34 were worth it.
	minPairSize, minPairPerHole = 50, 15
	// Three functions and more save more.
	minGroupSize, minGroupPerHole = 35, 10
	maxHoleCost                   = 3
	// Tables and constructors are long and compute little: at least one node in this many has
	// to call, compute or branch.
	maxPlain = 8
)

// repeatedLogic reports functions that differ in a few places, and blocks of code that occur
// in several places. duplicate-body has the functions that differ in nothing.
func repeatedLogic(c *context) []*diag.Finding {
	r := &repeats{context: c, byID: map[program.ID]*code{}, equal: map[[2]program.ID]bool{}, taken: map[program.ID][]span{}}
	atoms := map[*program.Package][]uint64{}
	copies := map[string]bool{}
	for _, s := range c.Symbols {
		if s.Body == nil || len(s.Body.Stmts) == 0 || !s.Handwritten() || s.File.Constrained || s.Body.Twin {
			continue
		}
		if atoms[s.Pkg] == nil {
			atoms[s.Pkg] = r.hashes(s.Pkg.Atoms)
		}
		f := newCode(s, atoms[s.Pkg])
		r.byID[s.ID] = f
		if body := bodyKey(s); !copies[body] { // one copy stands for all that duplicate-body knows
			copies[body] = true
			r.codes = append(r.codes, f)
		}
	}
	slices.SortFunc(r.codes, func(a, b *code) int { return cmp.Compare(a.Name, b.Name) })
	return append(r.functions(), r.blocks()...)
}

type repeats struct {
	*context
	codes []*code
	byID  map[program.ID]*code
	// equal remembers which functions do the same.
	equal map[[2]program.ID]bool
	// taken holds the statements that a finding is about.
	taken map[program.ID][]span
}

// code is a function body, with sums over its statements.
type code struct {
	*program.Symbol
	// shape is a hash of all statements without names and literals.
	shape uint64
	// leaves holds the place of each statement's names in Body.Leaves, and the end of the last.
	leaves []int
	// size is that of each statement with the ones inside, and deep is a hash of its code that
	// leaves out which variable is which.
	size []int
	deep []uint64
	// list is the index behind the last statement of the list that each statement is in.
	list []int
}

func newCode(s *program.Symbol, atoms []uint64) *code {
	n := len(s.Body.Stmts)
	f := &code{Symbol: s, shape: hashStart, leaves: make([]int, n+1), size: make([]int, n), deep: make([]uint64, n), list: make([]int, n)}
	around := slices.Repeat([]int{n}, n) // where the statement around each one ends
	for i, stmt := range s.Body.Stmts {
		f.leaves[i+1] = f.leaves[i] + int(stmt.Leaves)
		f.shape = mix(f.shape, s.Pkg.Shapes[stmt.Shape])
		for j := i + 1; j < f.after(i); j = f.after(j) {
			around[j] = f.after(i)
		}
	}
	for i := n - 1; i >= 0; i-- {
		stmt := &s.Body.Stmts[i]
		h := s.Pkg.Shapes[stmt.Shape]
		for _, leaf := range s.Body.Leaves[f.leaves[i]:f.leaves[i+1]] {
			if leaf < 0 {
				h = mix(h, 1)
			} else {
				h = mix(h, atoms[leaf])
			}
		}
		f.size[i] = int(stmt.Size)
		for j := i + 1; j < f.after(i); j = f.after(j) {
			h = mix(h, f.deep[j])
			f.size[i] += f.size[j]
		}
		f.deep[i] = h
		if next := f.after(i); next == around[i] || s.Body.Stmts[next].First {
			f.list[i] = next
		} else {
			f.list[i] = f.list[next]
		}
	}
	return f
}

// after is the index behind a statement and those inside it.
func (f *code) after(i int) int { return i + int(f.Body.Stmts[i].Inner) + 1 }

// The hash is FNV-1a, for numbers instead of bytes.
const (
	hashStart = 14695981039346656037
	hashPrime = 1099511628211
)

func mix(h, x uint64) uint64 { return (h ^ x) * hashPrime }

// hashes gives copies of a function the same hash, whatever their names.
func (r *repeats) hashes(atoms []string) []uint64 {
	texts := slices.Clone(atoms)
	for i, atom := range atoms {
		if kindOf(atom) == "func" {
			if s := r.function(atom); s != nil {
				texts[i] = bodyKey(s)
			}
		}
	}
	return hashes(texts)
}

func hashes(texts []string) []uint64 {
	out := make([]uint64, len(texts))
	for i, text := range texts {
		out[i] = hashStart
		for j := range len(text) {
			out[i] = mix(out[i], uint64(text[j]))
		}
	}
	return out
}

// functions finds functions with the same statements that name different things in few places.
func (r *repeats) functions() []*diag.Finding {
	byShape := map[uint64][]*code{}
	for _, f := range r.codes {
		byShape[f.shape] = append(byShape[f.shape], f)
	}
	var out []*diag.Finding
	for _, shape := range slices.Sorted(maps.Keys(byShape)) {
		for left := byShape[shape]; len(left) > 1; {
			var best []*variant
			for _, f := range left {
				if group := r.group(f, left); len(group) > len(best) {
					best = group
				}
			}
			if len(best) < 2 {
				break
			}
			if f := r.similar(best); f != nil {
				out = append(out, f)
			}
			left = slices.DeleteFunc(left, func(f *code) bool {
				return slices.ContainsFunc(best, func(v *variant) bool { return v.code == f })
			})
		}
	}
	return out
}

// variant is a function that does what the first of its group does, except for some places.
type variant struct {
	*code
	difference
}

// group collects the functions that one function could stand for.
func (r *repeats) group(f *code, all []*code) []*variant {
	group := []*variant{{code: f}}
	for _, g := range all {
		if g == f || r.apart(f, g) {
			continue
		}
		if d, ok := r.compare(f, g); ok && d.cost() <= maxHoleCost {
			group = append(group, &variant{g, d})
		}
	}
	return group
}

// apart tells whether two functions have to stay on their own whatever they do.
func (r *repeats) apart(f, g *code) bool {
	return f.Pkg != g.Pkg && (f.Pkg.Module != g.Pkg.Module || r.inScript(f.ID) || r.inScript(g.ID) ||
		len(splitVersions(r.context, []program.ID{f.ID, g.ID})) > 1)
}

// difference says what one function has where another has something else.
type difference struct {
	holes []hole
	// helpers are pairs of functions that do the same, one called on each side.
	helpers [][2]program.ID
}

// hole is a place in which two functions differ. The locals are -1 where the function has no
// variable there.
type hole struct {
	atoms  [2]string
	locals [2]int32
}

// cost says how much harder the holes make it to write the code once: a function has to
// become a parameter of a function type.
func (d *difference) cost() int {
	n := len(d.holes)
	for _, h := range d.holes {
		if kindOf(h.atoms[0]) == "func" {
			n++
		}
	}
	return n
}

// compare lists the differences between two functions of one shape. It fails if they use their
// variables in different ways, or if a parameter could not hold what differs.
func (r *repeats) compare(f, g *code) (difference, bool) {
	var d difference
	if f.shape != g.shape {
		return d, false
	}
	pairs := &pairing{f: f, g: g, to: map[int32]int32{}, from: map[int32]int32{}, methods: f.Decl.Kind == facts.Method && g.Decl.Kind == facts.Method}
	seen := map[[2]string]bool{}
	for i, a := range f.Body.Leaves {
		b := g.Body.Leaves[i]
		if a < 0 && b < 0 {
			if !pairs.add(-1-a, -1-b) {
				return d, false
			}
			continue
		}
		h := hole{atoms: [2]string{f.leaf(a), g.leaf(b)}, locals: [2]int32{max(-1, -1-a), max(-1, -1-b)}}
		if seen[h.atoms] || a >= 0 && b >= 0 && h.atoms[0] == h.atoms[1] {
			continue
		}
		seen[h.atoms] = true
		kind := kindOf(h.atoms[0])
		if kind == "type" || kind == "key" {
			return d, false
		}
		if kind == "func" {
			if x, y := r.function(h.atoms[0]), r.function(h.atoms[1]); x != nil && y != nil && r.same(x, y) {
				d.helpers = append(d.helpers, [2]program.ID{x.ID, y.ID})
				continue
			}
		}
		d.holes = append(d.holes, h)
	}
	// Left and right, first and last: the mirror image of the code is no variant of it.
	return d, !slices.ContainsFunc(d.holes, func(h hole) bool { return seen[[2]string{h.atoms[1], h.atoms[0]}] })
}

// kindOf is "func", "type", "field" or "key", and empty for values.
func kindOf(atom string) string {
	kind, _, ok := strings.Cut(atom, " ")
	if !ok || !slices.Contains([]string{"func", "type", "field", "key"}, kind) {
		return ""
	}
	return kind
}

// function finds the function of the project that an atom names.
func (r *repeats) function(atom string) *program.Symbol {
	id, ok := r.ByName[strings.TrimPrefix(atom, "func ")]
	if !ok || r.Symbols[id].Body == nil {
		return nil
	}
	return r.Symbols[id]
}

// same tells whether two functions do the same, be it with copies of the same helpers.
func (r *repeats) same(x, y *program.Symbol) bool {
	if bodyKey(x) == bodyKey(y) {
		return true
	}
	f, g := r.byID[x.ID], r.byID[y.ID]
	if f == nil || g == nil {
		return false // too short to know more
	}
	key := [2]program.ID{min(f.ID, g.ID), max(f.ID, g.ID)}
	known, ok := r.equal[key]
	if !ok {
		r.equal[key] = true // for functions that call each other
		d, ok := r.compare(f, g)
		known = ok && len(d.holes) == 0
		r.equal[key] = known
	}
	return known
}

// leaf is the atom, or the name of the local.
func (f *code) leaf(i int32) string {
	if i < 0 {
		i = f.Body.Locals[-1-i].Name
	}
	return f.Pkg.Atoms[i]
}

// pairing maps the variables of one function to those of another.
type pairing struct {
	f, g     *code
	to, from map[int32]int32
	// methods: the receivers may have different types.
	methods bool
}

// add fails if one of the two belongs to another variable, or if their types differ.
func (p *pairing) add(a, b int32) bool {
	to, known := p.to[a]
	from, taken := p.from[b]
	if known || taken {
		return known && taken && to == b && from == a
	}
	p.to[a], p.from[b] = b, a
	return p.methods && a == 0 && b == 0 || p.f.Pkg.Atoms[p.f.Body.Locals[a].Type] == p.g.Pkg.Atoms[p.g.Body.Locals[b].Type]
}

// similar reports a group of functions, or nothing if the code is not worth its parameters.
func (r *repeats) similar(group []*variant) *diag.Finding {
	first := group[0]
	most := 0
	for _, v := range group[1:] {
		most = max(most, v.cost())
	}
	least := minPairSize + minPairPerHole*most
	if len(group) > 2 {
		least = minGroupSize + minGroupPerHole*most
	}
	if first.Body.Size < least || most > 0 && first.Body.Logic*maxPlain < first.Body.Size {
		return nil
	}
	ids := make([]program.ID, len(group))
	keys := make([]string, len(group))
	f := &diag.Finding{At: r.At(first.ID), Evidence: []string{"here: `" + r.Display(first.ID) + "`"}}
	var places, helpers []string
	for i, v := range group {
		ids[i], keys[i] = v.ID, v.Name
		r.take(v.ID, span{0, len(v.Body.Stmts)})
		if i == 0 {
			continue
		}
		line := r.declPlace(v.ID) + ": `" + r.Display(v.ID) + "`"
		var changes []string
		for _, h := range v.holes {
			change := r.show(h.atoms[1]) + " for " + r.show(h.atoms[0])
			if r.show(h.atoms[1]) == r.show(h.atoms[0]) {
				change = "another text that begins with " + r.show(h.atoms[0])
			}
			changes = append(changes, change)
			places = append(places, r.show(h.atoms[0]))
		}
		for _, pair := range v.helpers {
			helpers = append(helpers, "`"+r.Display(pair[0])+"`")
		}
		if len(changes) > 0 {
			line += " has " + listed(changes)
		}
		f.Evidence = append(f.Evidence, line)
		f.Declared = append(f.Declared, r.At(v.ID))
	}
	places, helpers = sortedSet(places), sortedSet(helpers)
	f.Key = strings.Join(keys, ",")
	f.Message = listed(r.quoted(ids))
	if most == 0 {
		f.Message += " have the same code"
		f.Fix = r.oneCopy(ids, r.home(ids))
		if len(helpers) > 0 {
			f.Message += ", and so do the helpers they call"
			f.Fix += "; do the same with the copies of " + listed(helpers)
		}
	} else {
		f.Message += " differ in " + diag.Counted(len(places), "place") + " only"
		f.Fix = r.parameterFix(group, places)
	}
	f.LegitIf = "the functions are about to go different ways, so that a shared one would need a switch for each caller"
	return f
}

func sortedSet(texts []string) []string {
	slices.Sort(texts)
	return slices.Compact(texts)
}

// show prints an atom for people.
func (r *repeats) show(atom string) string {
	if name, ok := strings.CutPrefix(atom, kindOf(atom)+" "); ok {
		atom = r.Short(name)
	} else if !strings.ContainsAny(atom, "\"`' ") {
		atom = r.Short(atom)
	}
	atom, _, _ = strings.Cut(atom, "\x00")
	return "`" + strings.Trim(strings.Join(strings.Fields(atom), " "), "`") + "`"
}

// parameterFix says how to write the code once.
func (r *repeats) parameterFix(group []*variant, places []string) string {
	if len(group) == 2 {
		// One function may be the other with some parameters filled in.
		for side, general := range group {
			special := group[1-side]
			if r.serves(general.ID, special.ID) && !slices.ContainsFunc(group[1].holes, func(h hole) bool {
				return h.locals[side] < 0 || h.locals[side] >= general.Body.Params
			}) {
				return fmt.Sprintf("let `%s` call `%s`, which has a parameter for what differs", r.Display(special.ID), r.Display(general.ID))
			}
		}
	}
	paths := make([]string, len(group))
	for i, v := range group {
		paths[i] = v.Pkg.Path
	}
	return fmt.Sprintf("write the code once%s in a function that takes what differs (here %s), and call it from each of them", r.where(paths), listed(places))
}

// where names a place for code that several packages share.
func (r *repeats) where(paths []string) string {
	if !slices.ContainsFunc(paths, func(p string) bool { return p != paths[0] }) {
		return ","
	}
	for _, home := range paths {
		if !slices.ContainsFunc(paths, func(p string) bool {
			return p != home && (!slices.Contains(r.ByPath[p].Imports, home) || !r.CanImport(p, home) || r.ByPath[home].Public)
		}) {
			return fmt.Sprintf(" in `%s`, which the others import already,", home)
		}
	}
	dir := program.CommonDir(paths)
	if !program.Internal(dir) {
		dir = path.Join(dir, "internal")
	}
	return fmt.Sprintf(" in a package that all of them can import, such as one below `%s`,", dir)
}

func (r *repeats) take(id program.ID, s span) { r.taken[id] = append(r.taken[id], s) }
