package rules

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

const (
	// A copy in another package is one that nobody sees when they change this one, so less
	// code is enough to report it.
	minFarSize, minFarLogic   = 12, 2
	minNearSize, minNearLogic = 16, 3
	// Methods of several types look alike for the sake of an interface.
	minMethodSize = 30
	// A long switch computes nothing, and still has to be kept up to date in every copy.
	minTableSize, minTableLines = 40, 12
	// A new package for a few lines costs more than their copy. It is another matter when one
	// copy can serve the others as it is, or when there are many.
	minSharedLines, minPairLines = 5, 7
	manyPackages                 = 6
)

// duplicateBody reports functions with the same signature and the same resolved code.
func duplicateBody(c *context) []*diag.Finding {
	var out []*diag.Finding
	for _, class := range c.duplicates() {
		out = append(out, c.duplicate(class, c.home(class)))
	}
	return out
}

// findDuplicates gives the functions of each finding of duplicate-body.
func (c *context) findDuplicates() [][]program.ID {
	classes := map[string][]program.ID{}
	for _, s := range c.Symbols {
		if s.Body == nil || !s.Handwritten() || migration.MatchString(s.File.Path) || program.InExamples(s.File.Path) {
			continue
		}
		key := bodyKey(s)
		if s.File.Constrained {
			key += "\x00constrained" // code for every system cannot call it
		}
		if s.Body.OneLine {
			key += "\x00" + s.Pkg.Path // an import costs more than the line
		}
		classes[key] = append(classes[key], s.ID)
	}
	var out [][]program.ID
	report := func(class []program.ID) bool {
		if len(class) < 2 || !c.worthSharing(class) || c.aFamily(class) {
			return false
		}
		home := c.home(class)
		packages := len(c.byPackage(class))
		least := minSharedLines
		if len(class) == 2 && !c.related(class[0], class[1]) {
			least = minPairLines
		}
		if packages > 1 && packages < manyPackages && (home == program.None || !c.Exported(c.Symbols[home])) && c.shortest(class) < least {
			return false
		}
		out = append(out, class)
		return true
	}
	for _, key := range slices.Sorted(maps.Keys(classes)) {
		for _, class := range splitVersions(c, classes[key]) {
			// One more copy must not hide the others: when all of them are not worth a finding,
			// those that one copy can serve may be, and those in one package.
			if len(c.byPackage(class)) > 1 {
				class = slices.DeleteFunc(class, c.inScript)
			}
			if report(class) || report(c.served(class)) {
				continue
			}
			for _, near := range c.byPackage(class) {
				report(near)
			}
		}
	}
	return out
}

// migration: a step that has run somewhere stays as it was, whatever becomes of the others.
var migration = regexp.MustCompile(`(^|/)migrations?/[^/]*\d[^/]*$`)

// bodyKey is equal for functions with the same signature and body.
func bodyKey(s *program.Symbol) string { return s.Decl.Type + "\x00" + s.Body.Hash }

// aFamily tells whether the copies stand in files such as counters_ruby.go and counters_php.go, and
// are called rubyComments and phpComments: one for each kind, and the same by chance.
func (c *context) aFamily(class []program.ID) bool {
	first := c.Symbols[class[0]]
	stem, rest := "", ""
	for _, id := range class {
		s := c.Symbols[id]
		name := strings.TrimSuffix(path.Base(s.File.Path), ".go")
		at := strings.LastIndexByte(name, '_')
		if at < 0 || s.Pkg != first.Pkg {
			return false
		}
		before, after, ok := strings.Cut(strings.ToLower(s.Decl.Name), name[at+1:])
		if !ok || stem != "" && (name[:at] != stem || before+after != rest) {
			return false
		}
		stem, rest = name[:at], before+after
	}
	return true
}

// related tells whether two copies in different packages belong together: one package imports the
// other, or somebody has copied the comment as well.
func (c *context) related(x, y program.ID) bool {
	s, t := c.Symbols[x], c.Symbols[y]
	return slices.Contains(s.Pkg.Imports, t.Pkg.Path) || slices.Contains(t.Pkg.Imports, s.Pkg.Path) || sameDoc(s.Body.Doc, t.Body.Doc)
}

// sameDoc compares doc comments without their first word, which is the name of the function.
func sameDoc(x, y string) bool {
	_, x, ok := strings.Cut(x, " ")
	_, y, _ = strings.Cut(y, " ")
	return ok && x == y
}

// byPackage splits copies by the package they are in.
func (c *context) byPackage(class []program.ID) [][]program.ID {
	parts := map[string][]program.ID{}
	for _, id := range class {
		parts[c.Symbols[id].Pkg.Path] = append(parts[c.Symbols[id].Pkg.Path], id)
	}
	var out [][]program.ID
	for _, path := range slices.Sorted(maps.Keys(parts)) {
		out = append(out, parts[path])
	}
	return out
}

var scriptDir = regexp.MustCompile(`(^|/)(helpers?|scripts?|tools?|hack|examples?|conformance|contrib|misc)(/|$)`)

// inScript: commands beside the program often have to work on their own.
func (c *context) inScript(id program.ID) bool {
	s := c.Symbols[id]
	return s.Pkg.Name == "main" && scriptDir.MatchString(path.Dir(s.File.Path))
}

// served finds the copy that most others can call, and gives it with those.
func (c *context) served(class []program.ID) []program.ID {
	var best []program.ID
	bestExported := false
	for _, home := range class {
		if c.Symbols[home].Decl.Kind == facts.Method {
			continue
		}
		var group []program.ID
		for _, id := range class {
			if c.serves(home, id) {
				group = append(group, id)
			}
		}
		exported := c.Exported(c.Symbols[home])
		if len(group) > len(best) || len(group) == len(best) && exported && !bestExported {
			best, bestExported = group, exported
		}
	}
	return best
}

// serves tells whether the code around a copy can call another copy. That must not bring
// packages together that had nothing to do with each other, nor grow a public API.
func (c *context) serves(home, id program.ID) bool {
	s, from := c.Symbols[home], c.Symbols[id].Pkg
	return from == s.Pkg || slices.Contains(from.Imports, s.Pkg.Path) && c.CanImport(from.Path, s.Pkg.Path) && (!s.Pkg.Public || c.Exported(s))
}

// shortest counts the lines of the body that has the fewest.
func (c *context) shortest(class []program.ID) int {
	lines := math.MaxInt
	for _, id := range class {
		d := c.Symbols[id].Decl
		lines = min(lines, d.ToLine-d.FromLine-1)
	}
	return lines
}

func (c *context) worthSharing(class []program.ID) bool {
	size, logic := minNearSize, minNearLogic
	first := c.Symbols[class[0]]
	for _, id := range class {
		if c.Symbols[id].Body.Twin {
			return false
		}
		if c.Symbols[id].Pkg != first.Pkg {
			size, logic = minFarSize, minFarLogic
		}
	}
	for _, id := range class {
		if c.Symbols[id].Decl.Kind == facts.Method && c.Symbols[id].Parent != first.Parent {
			size = max(size, minMethodSize)
		}
	}
	return first.Body.Size >= size && first.Body.Logic >= logic ||
		first.Body.Branches > 0 && first.Body.Size >= minTableSize && c.shortest(class) >= minTableLines
}

var versionPart = regexp.MustCompile(`^v\d+((alpha|beta)\d+)?$`)

// splitVersions keeps copies in packages such as v1 and v2 apart: they must be able to change
// on their own.
func splitVersions(c *context, class []program.ID) [][]program.ID {
	byVersion := map[string][]program.ID{}
	for _, id := range class {
		version := ""
		for part := range strings.SplitSeq(c.Symbols[id].Pkg.Path, "/") {
			if versionPart.MatchString(part) {
				version = part
			}
		}
		byVersion[version] = append(byVersion[version], id)
	}
	var out [][]program.ID
	for _, v := range slices.Sorted(maps.Keys(byVersion)) {
		out = append(out, byVersion[v])
	}
	return out
}

func (c *context) duplicate(class []program.ID, home program.ID) *diag.Finding {
	class = slices.SortedFunc(slices.Values(class), func(a, b program.ID) int { return cmp.Compare(c.Symbols[a].Name, c.Symbols[b].Name) })
	// The finding points at a copy to delete.
	at := class[0]
	if at == home {
		at = class[1]
	}
	names := make([]string, len(class))
	keys := make([]string, len(class))
	f := &diag.Finding{At: c.At(at)}
	for i, id := range class {
		names[i], keys[i] = "`"+c.Display(id)+"`", c.Symbols[id].Name
		if id == at {
			f.Evidence = append([]string{"here: " + names[i]}, f.Evidence...)
			continue
		}
		f.Evidence = append(f.Evidence, c.declPlace(id)+": "+names[i])
		f.Declared = append(f.Declared, c.At(id))
	}
	f.Key = strings.Join(keys, ",")
	f.Message = listed(names) + " have the same signature and body"
	f.Fix = c.shareFix(class, home)
	f.LegitIf = "the copies must be able to change apart, for example because each follows its own external format"
	return f
}

// home picks the copy that all the others can call, None if there is no such copy.
func (c *context) home(class []program.ID) program.ID {
	best := program.None
	better := func(a, b program.ID) bool {
		x, y := c.Symbols[a], c.Symbols[b]
		if ex, ey := c.Exported(x), c.Exported(y); ex != ey {
			return ex
		}
		return cmp.Or(cmp.Compare(len(x.Name), len(y.Name)), cmp.Compare(x.Name, y.Name)) < 0
	}
	for _, id := range class {
		s := c.Symbols[id]
		if s.Decl.Kind == facts.Method {
			continue // a caller would need a value of its type
		}
		reachable := !slices.ContainsFunc(class, func(other program.ID) bool { return !c.serves(id, other) })
		if reachable && (best == program.None || better(id, best)) {
			best = id
		}
	}
	return best
}

// shareFix says where the one copy should be. Short helpers that need nothing of the project
// may have a twin in the standard library. If gokage does not know which, it says so before
// anybody makes a new home for the code.
func (c *context) shareFix(class []program.ID, home program.ID) string {
	if fix := c.libraryFix(class); fix != "" {
		return fix
	}
	fix := c.oneCopy(class, home)
	served := home != program.None && (c.Exported(c.Symbols[home]) || len(c.byPackage(class)) == 1)
	if served || slices.ContainsFunc(c.Symbols[class[0]].Out, func(i int32) bool { return c.Symbols[c.Refs[i].To].Decl != nil }) {
		return fix
	}
	return "use the standard library if it has such a function; else " + fix
}

// libraryFix names the function of the standard library that the copies repeat. It is empty if
// gokage knows none, or one of the copies cannot use it.
func (c *context) libraryFix(class []program.ID) string {
	var twin libraryTwin
	replaceable := true
	for _, id := range class {
		s := c.Symbols[id]
		t, ok := c.twinOf(s)
		if !ok || t.knownTo(s) {
			return ""
		}
		twin, replaceable = t, replaceable && c.replaceable(s, t)
	}
	fix := fmt.Sprintf("write `%s` as the body of each: one line is not worth a shared function", twin.statement())
	switch {
	case replaceable:
		fix = fmt.Sprintf("delete all of them and use `%s` instead", twin.call)
	case twin.takesParams():
		fix = fmt.Sprintf("use `%s` instead of all of them; for one that has to stay it is enough as the body", twin.call)
	}
	if twin.Note != "" {
		fix += "; " + twin.Note
	}
	return fix
}

func (c *context) oneCopy(class []program.ID, home program.ID) string {
	if home == program.None {
		if c.Symbols[class[0]].Decl.Kind == facts.Method {
			return "move the code into one function and call it from each of the methods"
		}
		paths := make([]string, len(class))
		for i, id := range class {
			paths[i] = c.Symbols[id].Pkg.Path
		}
		if slices.ContainsFunc(class, func(id program.ID) bool { return c.Symbols[id].Pkg.Module != c.Symbols[class[0]].Pkg.Module }) {
			return "move one copy into a module that the modules of all of them can require, and call it from each place"
		}
		return fmt.Sprintf("move one copy into a package that all of them can import, such as one below `%s`, and call it from each place", program.SharedDir(paths))
	}
	s := c.Symbols[home]
	var others []program.ID
	far := false
	for _, id := range class {
		if id != home {
			others = append(others, id)
			far = far || c.Symbols[id].Pkg != s.Pkg
		}
	}
	name := "`" + c.Display(home) + "`"
	fix := fmt.Sprintf("delete %s and call %s instead", listed(c.quoted(others)), name)
	if far && !c.Exported(s) {
		fix = fmt.Sprintf("export %s, then delete %s and call it instead", name, listed(c.quoted(others)))
	}
	if far {
		fix += fmt.Sprintf(" (import `%s`)", s.Pkg.Path)
	}
	return fix
}
