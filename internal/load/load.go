// Package load turns a Go project into facts. It asks the go command what the packages are,
// type-checks the ones that changed and keeps the facts of the others in a cache.
package load

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/PfauLabs/gokage/internal/facts"
)

// Result is a loaded project.
type Result struct {
	// Config names the build configuration that was loaded.
	Config  string
	Program *facts.Program
	// PackageNames gives the name of each package by its import path.
	PackageNames map[string]string
}

// Overlay holds contents to use in place of files on disk, by absolute path.
type Overlay map[string][]byte

func (o Overlay) read(name string) ([]byte, error) {
	if text, ok := o[name]; ok {
		return text, nil
	}
	return os.ReadFile(name)
}

// BuildError says that the project does not compile, so there are no facts to trust.
type BuildError struct{ Messages []string }

func (e *BuildError) Error() string {
	const shown = 30
	list := e.Messages
	more := ""
	if len(list) > shown {
		more = fmt.Sprintf("\n  and %d more", len(list)-shown)
		list = list[:shown]
	}
	return "the project does not compile, so its facts would be incomplete:\n  " + strings.Join(list, "\n  ") + more
}

// Project is a module or workspace with the settings that the go command has there.
type Project struct {
	// Root is the absolute directory of the module or workspace.
	Root string
	env  goEnv
}

// Open finds the workspace around dir, or else its module.
func Open(dir string) (*Project, error) {
	env, err := readEnv(&tool{dir: dir})
	if err != nil {
		return nil, err
	}
	if env.inWorkspace() {
		return &Project{filepath.Dir(env.GOWORK), env}, nil
	}
	if !strings.HasSuffix(env.GOMOD, "go.mod") {
		return nil, fmt.Errorf("%s is not inside a Go module or workspace", dir)
	}
	return &Project{filepath.Dir(env.GOMOD), env}, nil
}

func (env goEnv) inWorkspace() bool { return env.GOWORK != "" && env.GOWORK != "off" }

// Load loads the project with the given build tags.
func (p *Project) Load(tags []string, overlay Overlay) (*Result, error) {
	if err := checkVersion(p.env.GOVERSION); err != nil {
		return nil, err
	}
	store, err := openCache()
	if err != nil {
		return nil, err
	}
	l := &project{env: p.env, root: p.Root, tags: tags, store: store, overlay: overlay}
	res, err := l.load()
	if err != nil {
		return nil, err
	}
	return res, store.trim()
}

type project struct {
	env   goEnv
	root  string
	tags  []string
	store *cache
	// overlay never adds files, so directory listings do not need it.
	overlay Overlay
	// opened holds the Go files that were read to find out what changed, until the packages they
	// belong to have been extracted.
	opened sync.Map

	pkgs []*listed
	// keys names the content of each package, by ImportPath.
	keys map[string]string
}

// read gives the content of a file.
func (p *project) read(name string) (src []byte, known bool, err error) {
	if text, ok := p.opened.Load(name); ok {
		return text.([]byte), true, nil
	}
	src, err = p.overlay.read(name)
	return src, false, err
}

func (p *project) load() (*Result, error) {
	tree, err := walk(p.root)
	if err != nil {
		return nil, err
	}
	if readFiles(tree, p.readIndex(), p.overlay, &p.opened) && len(p.overlay) == 0 {
		if err := p.writeIndex(tree); err != nil {
			return nil, err
		}
	}
	if err := p.list(tree); err != nil {
		return nil, err
	}
	if msgs := listErrors(p.pkgs); len(msgs) > 0 {
		return nil, &BuildError{Messages: msgs}
	}
	c := newChecker(p)
	if err := c.readSources(tree); err != nil {
		return nil, err
	}
	p.keys = c.packageKeys()

	todo := units(p.pkgs)
	if len(todo) == 0 {
		return nil, fmt.Errorf("no Go packages in %s", p.root)
	}
	var packages []*facts.Package
	foreign, err := p.foreign(c, func() (err error) {
		packages, err = c.extract(todo)
		return err
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(packages, func(a, b *facts.Package) int { return cmp.Compare(a.Path, b.Path) })

	packageNames := make(map[string]string, len(p.pkgs))
	for _, pkg := range p.pkgs {
		packageNames[pkg.path()] = pkg.Name
	}
	p.markCopied(tree, packages)
	analyzed := map[string]bool{}
	for _, u := range todo {
		for _, name := range u.files() {
			analyzed[name] = true
		}
	}
	prog := &facts.Program{Packages: packages, Modules: p.modules(), Foreign: foreign}
	prog.Offered = sync.OnceValue(func() *facts.Offered { return p.offers(tree, prog) })
	if err := p.unchecked(tree, analyzed, prog); err != nil {
		return nil, err
	}
	return &Result{
		Config:       p.config(),
		Program:      prog,
		PackageNames: packageNames,
	}, nil
}

var licenseFile = regexp.MustCompile(`(?i)^(licen[sc]e|copying)(-[\w.-]+?)?(\.(md|txt|rst))?$`)

// markCopied marks the files in and below directories with a license of their own, other than
// the roots of modules: that code comes from somewhere else.
func (p *project) markCopied(tree []*treeFile, packages []*facts.Package) {
	roots := map[string]bool{p.root: true}
	for _, pkg := range p.pkgs {
		if pkg.own() {
			roots[pkg.Module.Dir] = true
		}
	}
	licensed := map[string]bool{}
	for _, f := range tree {
		if dir := filepath.Dir(f.path); licenseFile.MatchString(filepath.Base(f.path)) && !roots[dir] {
			licensed[dir] = true
		}
	}
	if len(licensed) == 0 {
		return
	}
	for _, pkg := range packages {
		for i := range pkg.Files {
			f := &pkg.Files[i]
			for dir := filepath.Dir(filepath.Join(p.root, filepath.FromSlash(f.Path))); within(p.root, dir); dir = filepath.Dir(dir) {
				if licensed[dir] {
					f.Copied = true
				}
				if roots[dir] {
					break
				}
			}
		}
	}
}

// config is the build configuration in words.
func (p *project) config() string {
	s := p.env.GOOS + "/" + p.env.GOARCH
	if p.env.Cgo == "0" {
		s += ", no cgo"
	}
	if len(p.tags) > 0 {
		s += ", tags: " + strings.Join(p.tags, ",")
	}
	return s
}

// settings lists everything outside the sources that the type checker or `go list` depends on.
func (p *project) settings() string {
	e := p.env
	return strings.Join([]string{e.GOVERSION, e.GOOS, e.GOARCH, e.Cgo, e.GOEXPERIMENT, e.GOFLAGS, strings.Join(p.tags, ",")}, "\x00")
}

// listing is a cached answer of `go list`.
type listing struct {
	Pkgs []*listed
	// Outside names directories of the answer that are neither in the project nor in the
	// module cache, such as the target of a replace; Shape is what their files looked like.
	Outside []string
	Shape   string
}

func (p *project) list(tree []*treeFile) error {
	h := sha256.New()
	fmt.Fprintf(h, "list %d\n%s\n%s\n%s\n", facts.Version, p.settings(), p.env.GOWORK, p.env.GOROOT)
	key := shapeOf(h, tree)
	var known listing
	if p.store.get(key, &known) {
		shape, err := outsideShape(known.Outside)
		if err == nil && shape == known.Shape {
			p.pkgs = known.Pkgs
			return nil
		}
	}

	// With a default.pgo beside a main package, every package it needs would come twice, the second
	// time as compiled for this profile.
	t := &tool{dir: p.root, flags: []string{"-mod=readonly", "-pgo=off"}}
	if len(p.tags) > 0 {
		t.flags = append(t.flags, "-tags="+strings.Join(p.tags, ","))
	}
	vendored := slices.ContainsFunc(tree, func(f *treeFile) bool {
		return f.path == filepath.Join(p.root, "vendor", "modules.txt")
	})
	if vendored {
		t.flags[0] = "-mod=vendor"
	}
	pattern := "./..."
	if p.env.inWorkspace() {
		pattern = "work"
		if !vendored { // with a vendor directory the go command has no sums to add
			// Each run has its own: on Windows, writing a file that the go command of another run
			// has open fails, or stops that command.
			dir, err := os.MkdirTemp(p.store.dir, "work-")
			if err != nil {
				return fmt.Errorf("copy go.work: %w", err)
			}
			defer os.RemoveAll(dir)
			shadow, err := shadowWork(t, p.env.GOWORK, dir)
			if err != nil {
				return err
			}
			t.env = append(t.env, "GOWORK="+shadow)
		}
	}
	pkgs, err := t.list(pattern)
	if err != nil {
		return err
	}
	p.pkgs = pkgs
	fresh := listing{Pkgs: pkgs, Outside: p.outside()}
	if fresh.Shape, err = outsideShape(fresh.Outside); err != nil {
		return err
	}
	return p.store.put(key, &fresh)
}

// immutable tells whether the files of a package cannot change under its version.
func (p *project) immutable(pkg *listed) bool {
	return pkg.Standard || within(p.env.GOMODCACHE, pkg.Dir)
}

func within(dir, path string) bool {
	return dir != "" && strings.HasPrefix(path, dir+string(filepath.Separator))
}

func (p *project) outside() []string {
	dirs := map[string]bool{}
	for _, pkg := range p.pkgs {
		if pkg.Dir != "" && !p.immutable(pkg) && pkg.Dir != p.root && !within(p.root, pkg.Dir) {
			dirs[pkg.Dir] = true
			if pkg.Module != nil && pkg.Module.Dir != "" {
				dirs[pkg.Module.Dir] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(dirs))
}

func outsideShape(dirs []string) (string, error) {
	seen := map[string]bool{}
	var files []*treeFile
	for _, dir := range dirs {
		found, err := walk(dir)
		if err != nil {
			return "", err
		}
		for _, f := range found {
			if !seen[f.path] {
				seen[f.path] = true
				files = append(files, f)
			}
		}
	}
	readFiles(files, nil, nil, nil)
	return shapeOf(sha256.New(), files), nil
}

// listErrors collects what `go list` found wrong with the packages, once each.
func listErrors(pkgs []*listed) []string {
	seen := map[string]bool{}
	var out []string
	add := func(e *listedError) {
		if e == nil {
			return
		}
		msg := strings.TrimSpace(e.Err)
		if e.Pos != "" {
			msg = e.Pos + ": " + msg
		}
		if !seen[msg] {
			seen[msg] = true
			out = append(out, msg)
		}
	}
	for _, p := range pkgs {
		add(p.Error)
		for _, e := range p.DepsErrors {
			add(e)
		}
	}
	return out
}

func (p *project) modules() []facts.Module {
	dirs := map[string]string{}
	for _, pkg := range p.pkgs {
		if pkg.own() {
			rel, err := filepath.Rel(p.root, pkg.Module.Dir)
			if err != nil {
				rel = pkg.Module.Dir // another drive on Windows
			}
			dirs[pkg.Module.Path] = filepath.ToSlash(rel)
		}
	}
	var out []facts.Module
	for _, path := range slices.Sorted(maps.Keys(dirs)) {
		out = append(out, facts.Module{Path: path, Dir: dirs[path]})
	}
	return out
}

// foreign finds the interfaces in the sources of dependencies, while meanwhile runs and reads
// some of them anyway. The answer depends only on which dependencies there are.
func (p *project) foreign(c *checker, meanwhile func() error) (map[facts.MethodShape][][]facts.MethodShape, error) {
	h := sha256.New()
	var deps []*listed
	for _, pkg := range p.pkgs {
		if !pkg.own() && pkg.ImportPath != "unsafe" {
			deps = append(deps, pkg)
			fmt.Fprintln(h, "foreign", p.keys[pkg.ImportPath])
		}
	}
	key := hex.EncodeToString(h.Sum(nil)[:16])
	var interfaces [][]facts.MethodShape
	if p.store.get(key, &interfaces) {
		if err := meanwhile(); err != nil {
			return nil, err
		}
	} else {
		var mu sync.Mutex
		c.onForeign = func(methods []facts.MethodShape) {
			mu.Lock()
			interfaces = append(interfaces, methods)
			mu.Unlock()
		}
		if err := meanwhile(); err != nil {
			return nil, err
		}
		forEach(deps, func(pkg *listed) {
			d := c.decls[pkg.ImportPath]
			if d.started.Load() {
				c.declarations(pkg) // may still be at work
			}
			if !d.reported {
				for _, name := range pkg.files() {
					c.header(pkg, name)
				}
			}
		})
		slices.SortFunc(interfaces, compareShapes)
		interfaces = slices.CompactFunc(interfaces, slices.Equal)
		if err := p.store.put(key, &interfaces); err != nil {
			return nil, err
		}
	}
	byMethod := map[facts.MethodShape][][]facts.MethodShape{}
	for _, methods := range interfaces {
		for _, m := range methods {
			byMethod[m] = append(byMethod[m], methods)
		}
	}
	return byMethod, nil
}

func compareShapes(a, b []facts.MethodShape) int {
	return slices.CompareFunc(a, b, func(x, y facts.MethodShape) int {
		return cmp.Or(cmp.Compare(x.Name, y.Name), cmp.Compare(x.Params, y.Params), cmp.Compare(x.Results, y.Results))
	})
}

// Compile runs `go build` and `go vet` on the project, with a file for the -overlay flag of the
// go command. Of vet, only errors of the compiler matter.
func (p *Project) Compile(tags []string, overlay string) error {
	pattern := "./..."
	if p.env.inWorkspace() {
		pattern = "work"
	}
	flags := []string{"-overlay=" + overlay, "-tags=" + strings.Join(tags, ",")}
	t := &tool{dir: p.Root}
	if _, err := t.output(slices.Concat([]string{"build", "-o", os.DevNull}, flags, []string{pattern})...); err != nil {
		return err
	}
	// Vet compiles the tests too. With only one cheap check on, it fails for nothing else.
	_, err := t.output(slices.Concat([]string{"vet", "-buildtag"}, flags, []string{pattern})...)
	return err
}
