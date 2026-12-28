package load

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// docReader finds commands in the documentation that name a package or a target that is not there.
type docReader struct {
	root string
	// modules has the directory of each module in the tree by its path, also those outside of the build.
	modules map[string]string
	// mains has the paths of the packages in the build, and whether they are commands.
	mains map[string]bool
	// built has the paths of the modules in the build.
	built map[string]bool
	// targets are those of the makefiles, nil if some may be unknown.
	targets map[string]bool
	// packages remembers what the packages that examples use have, by their directories.
	packages map[string]*exported
}

var (
	modulePath = regexp.MustCompile(`(?m)^module\s+"?([^\s"/][^\s"]*)`)
	targetLine = regexp.MustCompile(`(?m)^([^\s#:=][^:=#\n]*?)\s*::?(?:[^=]|$)`)
	// moreTargets finds what gives a makefile targets that a search for them does not see.
	moreTargets = regexp.MustCompile(`(?m)^\s*-?s?include\s|^[^\t#\n]*%[^\n]*:|\$\(eval|\$\(call|^\$`)
	goCommand   = regexp.MustCompile(`(?:^|[\s&;(])go\s+(run|install|build|test|get|vet)\s+((?:-(?:o|tags|ldflags|run|timeout|count|p|mod|bench)\s+(?:"[^"]*"|'[^']*'|\S+)\s+|-\S+\s+)*)([^\s;|&<>)"'` + "`" + `]+)`)
	goLine      = regexp.MustCompile(`^\s*(?:\$\s+)?go\s+(run|install|build|test|get)\s+[\w.-]`) // in a block that says it has Go code
	makeCommand = regexp.MustCompile(`^\s*(?:\$\s+)?make\s+([a-z][\w-]*)\s*(?:#.*)?$`)
	changesDir  = regexp.MustCompile(`(?:^|[\s&;(])cd\s+(\S+)|\s-C[\s=]`)
	remark      = regexp.MustCompile(`(^|\s)(#|//)\s`)
	// builds finds the directories that a build fills.
	builds = regexp.MustCompile(`^\./(build|dist|out|output|tmp|temp|bin|gen|generated|target)(/|$)`)
	// otherPlace finds "In the Harbor checkout" and "From Harbor, run".
	otherPlace = regexp.MustCompile(`\b[Ii]n(side)? (the|an?|your) [A-Z][\w-]+ (checkout|clone|repo(sitory)?)\b|^\W*From [A-Z][\w-]+([,:]|\W*$)`)
	recipe     = regexp.MustCompile(`^[a-z][\w.-]*:(\s+[a-z][\w.-]*)*\s*$`)
	// someTest finds the pattern for a single test, whose package stands for any.
	someTest = regexp.MustCompile(`-run[ =]["\x27^]*Test(Name|Foo|Bar|X+|Something|Specific\w*|Your\w*|My\w*|Func\w*|Example)\b`)
	// yours finds names that a reader has to replace, and texts for the users of a library.
	yours   = regexp.MustCompile(`(?i)\b(your|my|foo|bar|example|xxx|path/to|name)|(^|/)(pkg|package|project|module|plugin|service|dir|folder)$`)
	guides  = regexp.MustCompile(`(?i)(^|/)(website|content|guides?|tutorials?|skills?|examples?|templates?|blog)/`)
	majorAt = regexp.MustCompile(`/v\d+$`)
)

func newDocReader(p *project, tree []*treeFile) *docReader {
	d := &docReader{root: p.root, modules: map[string]string{}, mains: map[string]bool{}, built: map[string]bool{}, targets: map[string]bool{}, packages: map[string]*exported{}}
	for _, pkg := range p.pkgs {
		if pkg.own() && pkg.ForTest == "" {
			d.mains[pkg.path()] = pkg.Name == "main"
			d.built[pkg.Module.Path] = true
		}
	}
	unclear, made := false, false
	for _, f := range tree {
		switch base := filepath.Base(f.path); {
		case base == "go.mod":
			if src, err := p.overlay.read(f.path); err == nil {
				if m := modulePath.FindSubmatch(src); m != nil {
					// Tools may have a module of the same name below the project.
					if dir, ok := d.modules[string(m[1])]; !ok || len(filepath.Dir(f.path)) < len(dir) {
						d.modules[string(m[1])] = filepath.Dir(f.path)
					}
				}
			}
		case strings.EqualFold(base, "Makefile") || strings.EqualFold(base, "GNUmakefile") || strings.HasSuffix(base, ".mk"):
			src, err := p.overlay.read(f.path)
			if err != nil {
				continue
			}
			made = true
			unclear = unclear || moreTargets.Match(src)
			for _, m := range targetLine.FindAllSubmatch(src, -1) {
				for name := range strings.FieldsSeq(string(m[1])) {
					d.targets[name] = true
				}
			}
		}
	}
	if unclear || !made {
		d.targets = nil
	}
	return d
}

// commands looks at the blocks of code of the README in the root.
func (d *docReader) commands(lines []string, add func(kind facts.OfferKind, command, text string, line, col int)) {
	inside, moved := outside, false
	for i, l := range lines {
		if next, ok := inside.fence(l); ok {
			// "Run it from `../other`:" may stand some lines above. A block with targets shows a makefile.
			inside, moved = next, slices.ContainsFunc(lines[max(0, i-8):i], func(l string) bool { return strings.Contains(l, "../") || otherPlace.MatchString(l) }) ||
				next == ofCommands && slices.ContainsFunc(lines[i+1:i+1+blockEnd(lines[i+1:])], recipe.MatchString)
			continue
		}
		if inside == ofCode && !goLine.MatchString(l) || inside == outside || planned.MatchString(l) || someTest.MatchString(l) {
			continue
		}
		if m := remark.FindStringIndex(l); m != nil {
			l = l[:m[0]]
		}
		if m := changesDir.FindStringSubmatch(l); m != nil {
			moved = !d.isRoot(m[1])
		}
		for _, m := range goCommand.FindAllStringSubmatchIndex(l, -1) {
			verb, target := l[m[2]:m[3]], l[m[6]:m[7]]
			if d.lacks(verb, target, moved) {
				add(facts.OfferPackage, "go "+verb, target, i, m[6])
			}
		}
		if m := makeCommand.FindStringSubmatchIndex(l); m != nil && inside == ofCommands && d.targets != nil && !moved && !d.targets[l[m[2]:m[3]]] {
			add(facts.OfferTarget, "make", l[m[2]:m[3]], i, m[2])
		}
	}
}

// foreign tells whether a text belongs to a copy of another project, which has a module of its own.
func (d *docReader) foreign(rel string) bool {
	root, near := "", ""
	depth := -1
	for module, dir := range d.modules {
		if dir == d.root {
			root = module
		}
		if inner, err := filepath.Rel(d.root, dir); err == nil {
			inner = filepath.ToSlash(inner)
			if inner != "." && strings.HasPrefix(rel, inner+"/") && len(inner) > depth {
				near, depth = module, len(inner)
			}
		}
	}
	return root != "" && near != "" && !strings.HasPrefix(near, root+"/") && owner(root) != owner(near)
}

// owner gives the beginning of a module path that all modules of a repository have.
func owner(module string) string {
	parts := strings.Split(module, "/")
	return strings.Join(parts[:min(len(parts), 3)], "/")
}

// blockEnd counts the lines up to the end of a block of code.
func blockEnd(lines []string) int {
	if n := slices.IndexFunc(lines, fence.MatchString); n >= 0 {
		return n
	}
	return len(lines)
}

// isRoot tells whether `cd name` leads to the project, as after `git clone`.
func (d *docReader) isRoot(name string) bool {
	name = path.Base(strings.Trim(name, `"'`))
	if name == filepath.Base(d.root) {
		return true
	}
	for module, dir := range d.modules {
		if dir == d.root && path.Base(majorAt.ReplaceAllString(module, "")) == name {
			return true
		}
	}
	return false
}

// lacks tells whether a package that the go command shall take is missing.
func (d *docReader) lacks(verb, target string, moved bool) bool {
	target, _, _ = strings.Cut(target, "@")
	target = strings.TrimSuffix(target, "/")
	if strings.ContainsAny(target, "$*{[%<\\") || strings.Contains(target, "...") {
		return false
	}
	if strings.HasPrefix(target, "./") {
		if moved || yours.MatchString(target) || builds.MatchString(target) || strings.HasPrefix(path.Base(target), ".") {
			return false
		}
		from := []string{d.root}
		for _, dir := range d.modules {
			from = append(from, dir)
		}
		return !slices.ContainsFunc(from, func(dir string) bool { return exists(filepath.Join(dir, filepath.FromSlash(target))) })
	}
	module := d.moduleOf(target)
	if module == "" || verb == "build" || verb == "test" || verb == "vet" {
		return false
	}
	if isMain, ok := d.mains[target]; ok {
		return !isMain && (verb == "install" || verb == "run")
	}
	inner := strings.TrimPrefix(strings.TrimPrefix(target, module), "/")
	if yours.MatchString(inner) {
		return false
	}
	if inner == "" {
		return verb == "install" && d.built[module] // there is no package at the root
	}
	return !exists(filepath.Join(d.modules[module], filepath.FromSlash(inner)))
}

// moduleOf gives the module of the project that a package belongs to, "" for others.
func (d *docReader) moduleOf(target string) string {
	module := ""
	for m := range d.modules {
		if (target == m || strings.HasPrefix(target, m+"/")) && len(m) > len(module) {
			module = m
		}
	}
	return module
}

func exists(name string) bool {
	_, err := os.Stat(name)
	return err == nil
}
