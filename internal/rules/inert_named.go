package rules

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// named is a place that declares a flag or a setting, or asks for one, by its name.
type named struct {
	*facts.NameUse
	pkg *program.Package
	// on is the command that alone has the flag, None if others may have it too.
	on program.ID
	// at is the place of the lookup when the name stands in another function.
	at string
	// library is the one that keeps the name, see library.
	library string
}

// registry is what the project does with the flags of its command line, or with the settings
// that a library such as viper keeps by their names.
type registry struct {
	*context
	// kind is "flag" or "setting".
	kind     string
	declared []named
	// asked holds the lookups and declaredBy the declarations of each name.
	asked, declaredBy map[string][]named
	// mentioned holds the settings whose names stand anywhere else.
	mentioned map[string]bool
	// open names the libraries that the project may ask by names that gokage does not know (""
	// stands for all of them), and visited those where it reads the values of whatever flags there
	// are. See library.
	open, visited map[string]bool
	// listed has the places that go over everything a library has.
	listed map[string][]string
	// fills lists the flags that fill a field or variable.
	fills   map[program.ID][]named
	reached map[program.ID]map[program.ID]bool
	byName  map[string][]*program.Symbol // methods
	asks    map[string][]program.ID      // see interfaceMethods
	inits   map[*program.Package][]int
	// commands are the symbols that the project declares flags on.
	commands map[program.ID]bool
}

// library names who makes a function or type: "flag", or "github.com/spf13" for pflag and cobra,
// which belong together.
func library(callee string) string {
	parts := strings.SplitN(strings.TrimLeft(callee, "(*"), "/", 3)
	if len(parts) < 2 {
		name, _, _ := strings.Cut(parts[0], ".")
		return name
	}
	return parts[0] + "/" + parts[1]
}

func (c *context) flags() *registry {
	known := c.models.Config
	return c.newRegistry("flag", slices.Concat(known.Named, known.Flags), known.Lookups, known.Sweeps)
}

func (c *context) settings() *registry {
	known := c.models.Config
	return c.newRegistry("setting", known.Settings, known.SettingLookups, known.SettingSweeps)
}

func (c *context) newRegistry(kind string, declare, lookups, sweeps []string) *registry {
	g := &registry{context: c, kind: kind, asked: map[string][]named{}, declaredBy: map[string][]named{}, open: map[string]bool{}, visited: map[string]bool{}, listed: map[string][]string{}, mentioned: map[string]bool{}, commands: map[program.ID]bool{},
		fills: map[program.ID][]named{}, reached: map[program.ID]map[program.ID]bool{}}
	var loose []named
	byHand := map[string]bool{}
	for _, pkg := range c.Sorted() {
		for _, m := range pkg.Mentions {
			byHand[m.Name] = byHand[m.Name] || m.Argument && !pkg.TestSupport
		}
	}
	for _, pkg := range c.Sorted() {
		if pkg.TestSupport {
			continue
		}
		for _, call := range pkg.Calls {
			from := pkg.ID(call.From)
			if name := pkg.Foreign[call.Callee]; !pkg.Files[call.File].Test && models.Match(sweeps, name) && (from == program.None || c.live()[from]) {
				g.open[""] = true
			}
		}
		for i := range pkg.NameUses {
			u := named{NameUse: &pkg.NameUses[i], pkg: pkg, on: program.None, library: library(pkg.NameUses[i].Callee)}
			switch {
			case kind == "flag" && u.Computed && models.Match(c.models.Config.Binders, u.Callee):
				g.open[""] = true
			case models.Match(c.models.Config.Values, u.Callee):
				g.visited[u.library] = true
			case models.Match(lookups, u.Callee):
				for _, name := range u.Names {
					g.asked[g.fold(name)] = append(g.asked[g.fold(name)], u)
				}
				switch {
				case u.Computed:
					g.open[u.library] = true
				case u.Every:
					g.listed[u.library] = append(g.listed[u.library], u.place())
				case len(u.Names) == 0:
					loose = append(loose, u)
				}
			case len(u.Names) > 0 && models.Match(declare, u.Callee) && (kind != "flag" || !byHand[u.Names[0]]):
				g.declare(u)
			}
		}
	}
	g.followNames(loose)
	return g
}

func (g *registry) declare(u named) {
	if models.Match(g.models.Config.Commands, u.Through) {
		u.on = u.pkg.ID(u.On)
	}
	g.declared = append(g.declared, u)
	if u.On != facts.None {
		g.commands[u.pkg.ID(u.On)] = true
	}
	for _, name := range g.namesOf(u) {
		g.declaredBy[name] = append(g.declaredBy[name], u)
	}
	if u.To != facts.None {
		g.fills[u.pkg.ID(u.To)] = append(g.fills[u.pkg.ID(u.To)], u)
	}
}

// namesOf lists the names that code can ask for. A setting has one, and other texts beside it
// are environment variables.
func (g *registry) namesOf(u named) []string {
	if g.kind == "setting" {
		return []string{g.fold(u.Names[0])}
	}
	return u.Names
}

// fold: the names of settings do not depend on upper and lower case.
func (g *registry) fold(name string) string {
	if g.kind == "setting" {
		return strings.ToLower(name)
	}
	return name
}

// mentions finds the names that stand in the code of each function and variable.
func (g *registry) mentions() map[program.ID][]named {
	wholeMaps := map[program.ID]bool{}
	for _, pkg := range g.Sorted() {
		for _, k := range pkg.WholeMaps {
			wholeMaps[pkg.ID(k)] = true
		}
	}
	out := map[program.ID][]named{}
	for _, pkg := range g.Sorted() {
		if pkg.TestSupport {
			continue
		}
		for _, m := range pkg.Mentions {
			if m.Argument {
				continue
			}
			// `if !known[key]` checks the names that somebody else asks for.
			if from := pkg.ID(m.From); !m.Member || wholeMaps[from] {
				out[from] = append(out[from], named{NameUse: &facts.NameUse{From: m.From, Names: []string{m.Name}}, pkg: pkg, on: program.None})
			}
		}
	}
	return out
}

// followNames finds what lookups ask for that have the name in a variable. It comes from the
// functions that lead there, from what these or the lookup itself use, or from the
// initialization of a package. A setting can also be read from its file without the library, so
// that every mention counts.
func (g *registry) followNames(loose []named) {
	if len(g.declared) == 0 || g.kind == "flag" && len(loose) == 0 {
		return
	}
	mentions := g.mentions()
	if g.kind == "setting" {
		for _, found := range mentions {
			for _, m := range found {
				g.mentioned[g.fold(m.Names[0])] = true
			}
		}
		return
	}
	type source struct {
		library string
		id      program.ID
	}
	seen := map[source]bool{}
	for _, l := range loose {
		sources := map[program.ID]bool{program.None: true}
		if at := l.pkg.ID(l.From); at != program.None {
			maps.Copy(sources, g.reach(at))
			for id := range g.leadTo(at) {
				sources[id] = true
				for _, i := range g.Symbols[id].Out {
					sources[g.Refs[i].To] = true
				}
			}
		}
		for _, id := range slices.Sorted(maps.Keys(sources)) {
			if !seen[source{l.library, id}] {
				seen[source{l.library, id}] = true
				for _, m := range mentions[id] {
					m.at, m.library = l.place(), l.library
					g.asked[m.Names[0]] = append(g.asked[m.Names[0]], m)
				}
			}
		}
	}
}

// leadTo finds the production code that names a symbol, directly, through other code or through a
// method of an interface with the name of one.
func (g *registry) leadTo(id program.ID) map[program.ID]bool {
	seen := map[program.ID]bool{id: true}
	for stack := []program.ID{id}; len(stack) > 0; {
		s := g.Symbols[stack[len(stack)-1]]
		stack = stack[:len(stack)-1]
		for _, i := range s.In {
			if r := &g.Refs[i]; !r.Test && r.From != program.None && !seen[r.From] {
				seen[r.From] = true
				stack = append(stack, r.From)
			}
		}
		if s.Decl != nil && s.Decl.Kind == facts.Method {
			for _, m := range g.interfaceMethods()[s.Decl.Name] {
				if !seen[m] {
					seen[m] = true
					stack = append(stack, m)
				}
			}
		}
	}
	return seen
}

// interfaceMethods lists the methods of the interfaces of the project by their names.
func (g *registry) interfaceMethods() map[string][]program.ID {
	if g.asks == nil {
		g.asks = map[string][]program.ID{}
		for _, s := range g.Symbols {
			if s.Decl != nil && s.Decl.Kind == facts.InterfaceMethod {
				g.asks[s.Decl.Name] = append(g.asks[s.Decl.Name], s.ID)
			}
		}
	}
	return g.asks
}

func (u named) place() string {
	if u.at != "" {
		return u.at
	}
	return posPlace(u.pkg, u.Pos)
}

// isAsked tells whether code may read the flag by one of its names, and lists the lookups that
// belong to other commands.
func (g *registry) isAsked(u named) (asked bool, others []string) {
	// Whoever gives the flag a variable reads it there, and lists the values for people or for
	// another process at most.
	if lib := u.library; g.open[""] || g.open[lib] || g.kind == "flag" && g.visited[lib] && !models.Match(g.models.Config.Flags, u.Callee) {
		return true, nil
	}
	forGit := slices.ContainsFunc(g.models.Config.GPGMarks, func(name string) bool {
		return slices.ContainsFunc(g.declaredBy[name], func(o named) bool { return o.pkg == u.pkg })
	})
	for _, name := range g.namesOf(u) {
		if forGit && slices.Contains(g.models.Config.GPGFlags, name) || g.UncheckedTexts[name] || slices.Contains(g.models.Config.Builtin, name) {
			return true, nil
		}
		for _, part := range g.partsOf(name) {
			// The word log somewhere is not the setting log of log.level.
			if g.mentioned[part] && (part == name || strings.HasSuffix(part, ".") || strings.HasSuffix(part, "-")) {
				return true, nil
			}
			for _, l := range g.asked[part] {
				if l.library != u.library {
					continue
				}
				if !g.elsewhere(u, name, l) {
					return true, nil
				}
				others = append(others, l.place())
			}
		}
	}
	return false, others
}

// partsOf gives a name with the beginnings that code can use for it: `"no-" + name`, and the
// setting log for log.level.
func (g *registry) partsOf(name string) []string {
	parts := []string{name}
	for i, r := range name {
		if r == '-' || r == '.' {
			parts = append(parts, name[:i+1])
		}
		if r == '.' && g.kind == "setting" {
			parts = append(parts, name[:i])
		}
	}
	return parts
}

// readsField tells whether code may read the flag that fills a field without the field.
func (g *registry) readsField(field program.ID, fill string) bool {
	if len(g.fills[field]) == 0 { // the name of the flag does not stand there
		return len(g.asked) > 0 || g.open[""] || g.open[library(fill)]
	}
	return slices.ContainsFunc(g.fills[field], func(u named) bool {
		asked, _ := g.isAsked(u)
		return asked || u.Kept || g.isDeprecated(u)
	})
}

// elsewhere tells whether a lookup is about the flag of another command: one that reaches the
// lookup and has a flag of this name, while the command of this flag does not get there.
func (g *registry) elsewhere(u named, name string, lookup named) bool {
	from := lookup.pkg.ID(lookup.From)
	if u.on == program.None || from == program.None || g.reach(u.on)[from] {
		return false
	}
	return slices.ContainsFunc(g.declaredBy[name], func(o named) bool {
		return o.on != program.None && o.on != u.on && g.reach(o.on)[from]
	})
}

// reach finds the code that a command may run: what its declaration names, and what the code
// that puts it together does.
func (g *registry) reach(command program.ID) map[program.ID]bool {
	if known := g.reached[command]; known != nil {
		return known
	}
	seen := map[program.ID]bool{command: true}
	stack := []program.ID{command}
	visit := func(id program.ID) {
		if id != program.None && !seen[id] {
			seen[id] = true
			stack = append(stack, id)
		}
	}
	if s := g.Symbols[command]; s.Decl != nil && s.Decl.Kind == facts.Var {
		builders := map[program.ID]bool{}
		for _, i := range s.In {
			r := &g.Refs[i]
			if r.Test {
				continue
			}
			if r.From != program.None {
				builders[r.From] = true
				continue
			}
			for _, j := range g.initRefs()[r.Pkg] { // init functions have no symbol
				if o := &g.Refs[j]; o.File == r.File && !g.commands[o.To] {
					visit(o.To)
				}
			}
		}
		for id := range builders {
			for _, i := range g.Symbols[id].Out {
				if to := g.Refs[i].To; !g.commands[to] {
					visit(to)
				}
			}
		}
	}
	for len(stack) > 0 {
		s := g.Symbols[stack[len(stack)-1]]
		stack = stack[:len(stack)-1]
		for _, i := range s.Out {
			visit(g.Refs[i].To)
		}
		if s.Decl != nil && s.Decl.Kind == facts.InterfaceMethod {
			for _, m := range g.methods(s.Decl.Name) {
				visit(m.ID)
			}
		}
	}
	g.reached[command] = seen
	return seen
}

// initRefs finds the uses that are in no declaration with a name, by package.
func (g *registry) initRefs() map[*program.Package][]int {
	if g.inits == nil {
		g.inits = map[*program.Package][]int{}
		for i := range g.Refs {
			if r := &g.Refs[i]; r.From == program.None && !r.Test {
				g.inits[r.Pkg] = append(g.inits[r.Pkg], i)
			}
		}
	}
	return g.inits
}

func (g *registry) methods(name string) []*program.Symbol {
	if g.byName == nil {
		g.byName = map[string][]*program.Symbol{}
		for _, s := range g.Symbols {
			if s.Decl != nil && s.Decl.Kind == facts.Method && !s.Test {
				g.byName[s.Decl.Name] = append(g.byName[s.Decl.Name], s)
			}
		}
	}
	return g.byName[name]
}

// inert reports what goes nowhere. Flags that fill a field are findings about the field.
func (g *registry) inert() []*diag.Finding {
	var out []*diag.Finding
	times := map[string]int{}
	for _, u := range g.declared {
		dead, holder := u.Unread, ""
		if u.To != facts.None {
			s := g.Symbols[u.pkg.ID(u.To)]
			if s.Decl == nil || s.Decl.Kind != facts.Var || !s.Handwritten() || g.IsPublic(s) || g.UsedUnseen(s) {
				continue
			}
			dead, holder = !g.fieldUses(s).read, "`"+g.Display(s.ID)+"`"
		}
		if file := u.pkg.Files[u.Pos.File]; !dead || file.Generated || file.Copied || u.Kept || g.isDeprecated(u) {
			continue
		}
		asked, others := g.isAsked(u)
		if asked || g.kind == "flag" && g.isDefault(u) {
			continue
		}
		key := g.keyOf(u)
		if times[key]++; times[key] > 1 {
			if g.kind == "setting" {
				continue // it has a default and an environment variable
			}
			key = fmt.Sprintf("%s %d", key, times[key])
		}
		out = append(out, g.inertName(u, key, holder, others))
	}
	return out
}

func (g *registry) keyOf(u named) string {
	if g.kind == "setting" {
		return "setting " + g.fold(u.Names[0])
	}
	for _, k := range []facts.Key{u.On, u.From} {
		if id := u.pkg.ID(k); id != program.None {
			return g.Symbols[id].Name + " " + u.Names[0]
		}
	}
	return u.pkg.Path + " " + u.Names[0]
}

// isDefault: `--session` stands beside `--global`, and the function that asks for the latter starts
// with a constant called Session. The flag says what happens anyway.
func (g *registry) isDefault(u named) bool {
	asks := map[program.ID]bool{} // for a flag that is declared beside this one
	for _, d := range g.declared {
		if d.pkg == u.pkg && d.On == u.On && d.From == u.From && d.Names[0] != u.Names[0] {
			for _, q := range g.asked[d.Names[0]] {
				asks[q.pkg.ID(q.From)] = true
			}
		}
	}
	delete(asks, program.None)
	return slices.ContainsFunc(g.Symbols, func(s *program.Symbol) bool {
		return s.Decl != nil && s.Decl.Kind == facts.Const && strings.EqualFold(s.Decl.Name, u.Names[0]) &&
			slices.ContainsFunc(s.In, func(i int32) bool { return asks[g.Refs[i].From] })
	})
}

// isDeprecated: the project tells the library that the flag is deprecated.
func (g *registry) isDeprecated(u named) bool {
	return slices.ContainsFunc(u.pkg.NameUses, func(o facts.NameUse) bool {
		return models.Match(g.models.Config.Deprecations, o.Callee) && slices.Contains(o.Names, u.Names[0])
	})
}

// keepFlag is why a flag cannot just go.
const keepFlag = "deleting the flag breaks the scripts that pass it, so once it has been released, mark it as deprecated first"

func (g *registry) inertName(u named, key, holder string, others []string) *diag.Finding {
	name := "`" + u.Names[0] + "`"
	asked := "no code asks for " + name
	if len(others) > 0 {
		asked = "the code that asks for " + name + " belongs to other commands: " + firstPlaces(others)
	}
	if places := g.listed[u.library]; len(places) > 0 {
		asked += "; " + firstPlaces(places) + " goes over all there are, whatever their names"
	}
	f := &diag.Finding{
		Key: key, At: program.Place(u.pkg, u.Pos),
		Message:  fmt.Sprintf("%s %s is accepted and has no effect", g.kind, name),
		Evidence: []string{fmt.Sprintf("`%s` declares it, and no code reads the value", u.Callee), asked},
		Fix:      fmt.Sprintf("read %s where it should take effect; %s", name, keepFlag),
		LegitIf:  name + " is accepted only so that older scripts keep working",
	}
	if holder != "" {
		f.Evidence[0] = fmt.Sprintf("`%s` fills %s, and no production code reads that", u.Callee, holder)
	}
	if g.kind == "setting" {
		f.Fix = fmt.Sprintf("read %s where it should take effect, or delete it with its documentation", name)
		f.LegitIf = name + " is accepted only so that older configurations keep working"
	}
	return f
}
