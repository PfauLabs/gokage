package load

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/PfauLabs/gokage/internal/extract"
	"github.com/PfauLabs/gokage/internal/facts"
)

// checker type-checks packages from source, all in one universe of types.
type checker struct {
	p      *project
	fset   *token.FileSet
	sizes  types.Sizes
	byPath map[string]*listed
	decls  map[string]*declared
	// sums holds the content of every file that can change between runs, as the cache keys
	// describe it, and headers what importers see of it.
	sums, headers map[string][sha256.Size]byte
	// moved is set when a file is no longer what its sum says.
	moved atomic.Bool
	// busy has a place for each package that may be read or checked for its importers at a time.
	busy chan struct{}
	// fields is shared by all extractions.
	fields sync.Map
	// onForeign receives the interfaces in the sources of dependencies.
	onForeign func([]facts.MethodShape)
}

// declared is a package as its importers see it: without function bodies.
type declared struct {
	once    sync.Once
	started atomic.Bool
	pkg     *types.Package
	// reported: onForeign has got the interfaces.
	reported bool
}

func newChecker(p *project) *checker {
	c := &checker{
		p:      p,
		fset:   token.NewFileSet(),
		sizes:  types.SizesFor("gc", p.env.GOARCH),
		byPath: map[string]*listed{},
		decls:  map[string]*declared{},
		sums:   map[string][sha256.Size]byte{}, headers: map[string][sha256.Size]byte{},
		busy: make(chan struct{}, runtime.GOMAXPROCS(0)),
	}
	for _, pkg := range p.pkgs {
		c.byPath[pkg.ImportPath] = pkg
		c.decls[pkg.ImportPath] = new(declared)
	}
	return c
}

// readSources finds the hashes of the files of all packages that can change under their version.
// Those of the project are known; others come from the target of a replace or from cgo.
func (c *checker) readSources(tree []*treeFile) error {
	known := make(map[string]*treeFile, len(tree))
	for _, f := range tree {
		known[f.path] = f
	}
	names := map[string]bool{}
	for _, pkg := range c.p.pkgs {
		if c.p.immutable(pkg) {
			continue
		}
		for _, name := range pkg.files() {
			if f := known[name]; f != nil && f.sum != [sha256.Size]byte{} {
				c.sums[name], c.headers[name] = f.sum, f.header
			} else {
				names[name] = true
			}
		}
	}
	var mu sync.Mutex
	var failed error
	forEach(slices.Collect(maps.Keys(names)), func(name string) {
		src, err := c.p.overlay.read(name)
		sum, header := sha256.Sum256(src), headerSum(src)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			failed = errors.Join(failed, err)
		}
		c.sums[name], c.headers[name] = sum, header
	})
	return failed
}

// packageKeys names each package by its settings, its sources and what it sees of its imports.
// That is their declarations, so an edit inside of a function leaves the importers alone.
func (c *checker) packageKeys() map[string]string {
	keys := make(map[string]string, len(c.p.pkgs))
	seen := make(map[string]string, len(c.p.pkgs)) // by importers
	settings := c.p.settings()
	for _, pkg := range c.p.pkgs { // dependencies come first in the answer of go list
		var imports strings.Builder
		for _, q := range pkg.Imports {
			fmt.Fprintf(&imports, "import %s %s\n", q, seen[pkg.resolve(q)])
		}
		name := func(sums map[string][sha256.Size]byte) string {
			h := sha256.New()
			fmt.Fprintf(h, "facts %d\n%s\n%s\n%s\n", facts.Version, settings, pkg.ImportPath, pkg.language())
			if c.p.immutable(pkg) {
				fmt.Fprintf(h, "%s\n", pkg.Dir) // names module and version
			}
			for _, name := range pkg.files() {
				fmt.Fprintf(h, "%s %x\n", c.rel(name), sums[name])
			}
			io.WriteString(h, imports.String())
			return hex.EncodeToString(h.Sum(nil)[:16])
		}
		seen[pkg.ImportPath] = name(c.headers)
		keys[pkg.ImportPath] = seen[pkg.ImportPath]
		if !c.p.immutable(pkg) {
			keys[pkg.ImportPath] = name(c.sums)
		}
	}
	return keys
}

// resolve finds the package that an import means inside p. `go list` gives most imports
// resolved already.
func (p *listed) resolve(path string) string {
	if to, ok := p.ImportMap[path]; ok {
		return to
	}
	return path
}

func (c *checker) rel(name string) string {
	if rel, err := filepath.Rel(c.p.root, name); err == nil {
		return filepath.ToSlash(rel)
	}
	return name
}

// source reads a file and notices if it has changed since its hash was taken.
func (c *checker) source(name string) ([]byte, error) {
	src, known, err := c.p.read(name)
	if err != nil {
		return nil, err
	}
	if sum, ok := c.sums[name]; ok && !known && sum != sha256.Sum256(src) {
		c.moved.Store(true)
	}
	return src, nil
}

// config makes the settings of one check. Imports of "C" are taken as they stand, so cgo
// never runs.
func (c *checker) config(pkg *listed, report func(error)) *types.Config {
	return &types.Config{
		GoVersion:   pkg.language(),
		Sizes:       c.sizes,
		FakeImportC: true,
		Error:       report,
		Importer:    importer{c, pkg},
	}
}

type importer struct {
	c   *checker
	pkg *listed
}

func (i importer) Import(path string) (*types.Package, error) {
	if path == "unsafe" {
		return types.Unsafe, nil
	}
	dep := i.c.byPath[i.pkg.resolve(path)]
	if dep == nil {
		return nil, fmt.Errorf("package %s is not in the answer of go list", path)
	}
	return i.c.declarations(dep), nil
}

// declarations checks a package without its function bodies. Errors are left to the check of
// the unit itself; those in dependencies matter only if they break one of ours.
func (c *checker) declarations(pkg *listed) *types.Package {
	d := c.decls[pkg.ImportPath]
	d.once.Do(func() {
		c.busy <- struct{}{}
		var files []*ast.File
		var needed []*listed
		for _, name := range pkg.files() {
			file := c.header(pkg, name)
			if file == nil {
				continue // cannot be read
			}
			trim(file, func(path string) string {
				if dep := c.byPath[pkg.resolve(path)]; dep != nil {
					return dep.Name
				}
				return ""
			})
			for _, spec := range file.Imports {
				if path, err := strconv.Unquote(spec.Path.Value); err == nil && c.byPath[pkg.resolve(path)] != nil {
					needed = append(needed, c.byPath[pkg.resolve(path)])
				}
			}
			files = append(files, file)
		}
		<-c.busy
		c.prepare(needed)
		for _, dep := range needed {
			c.declarations(dep) // else the check would wait for it while others want its turn
		}
		c.busy <- struct{}{}
		defer func() { <-c.busy }()
		conf := c.config(pkg, func(error) {})
		conf.IgnoreFuncBodies = true
		d.pkg, _ = conf.Check(pkg.path(), c.fset, files, nil)
	})
	return d.pkg
}

// prepare starts to check the packages that somebody is about to import, all at once.
func (c *checker) prepare(pkgs []*listed) {
	for _, pkg := range pkgs {
		if c.decls[pkg.ImportPath].started.CompareAndSwap(false, true) {
			go c.declarations(pkg)
		}
	}
}

// header parses a file for its importers. The interfaces in dependencies are reported on the
// way, also those inside of functions.
func (c *checker) header(pkg *listed, name string) *ast.File {
	src, err := c.source(name)
	if err != nil {
		return nil
	}
	report := c.onForeign
	if pkg.own() {
		report = nil
	}
	src = withoutBodies(src, func(body []byte) bool { return report != nil && bytes.Contains(body, []byte("interface")) })
	file, _ := parser.ParseFile(c.fset, name, src, parser.SkipObjectResolution)
	if file != nil && report != nil {
		interfaceMethods(file, report)
		c.decls[pkg.ImportPath].reported = true
	}
	return file
}

func interfaceMethods(file *ast.File, report func([]facts.MethodShape)) {
	ast.Inspect(file, func(n ast.Node) bool {
		it, ok := n.(*ast.InterfaceType)
		if !ok {
			return true
		}
		var methods []facts.MethodShape
		for _, m := range it.Methods.List {
			if sig, ok := m.Type.(*ast.FuncType); ok && len(m.Names) == 1 {
				methods = append(methods, facts.MethodShape{Name: m.Names[0].Name, Params: sig.Params.NumFields(), Results: sig.Results.NumFields()})
			}
		}
		if len(methods) > 0 {
			report(methods)
		}
		return true
	})
}

// extract gives the facts of the units, from the cache or else from the source, in any order.
func (c *checker) extract(units []*listed) ([]*facts.Package, error) {
	var mu sync.Mutex
	var out []*facts.Package
	var broken []string
	var failed error
	forEach(units, func(pkg *listed) {
		key := c.p.keys[pkg.ImportPath]
		var msgs []string
		var err error
		f := new(facts.Package)
		if !c.p.store.get(key, f) {
			f, msgs, err = c.unit(pkg)
			for _, name := range pkg.files() {
				c.p.opened.Delete(name)
			}
			if err == nil && len(msgs) == 0 && !c.moved.Load() {
				err = c.p.store.put(key, f)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		out = append(out, f)
		broken = append(broken, msgs...)
		failed = errors.Join(failed, err)
	})
	if len(broken) > 0 {
		slices.Sort(broken)
		return nil, &BuildError{Messages: slices.Compact(broken)}
	}
	return out, failed
}

// unit checks one package with its function bodies and tests, and extracts its facts.
func (c *checker) unit(pkg *listed) (*facts.Package, []string, error) {
	var files []*ast.File
	sources := map[*ast.File][]byte{}
	var msgs []string
	for _, name := range pkg.files() {
		var file *ast.File
		src, err := c.source(name)
		if err == nil {
			file, err = parser.ParseFile(c.fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
		}
		if err != nil {
			msgs = append(msgs, c.relative(err.Error()))
			continue
		}
		files = append(files, file)
		sources[file] = src
	}
	if len(msgs) > 0 {
		return nil, msgs, nil
	}
	var imports []*listed
	for _, path := range pkg.Imports {
		if dep := c.byPath[pkg.resolve(path)]; dep != nil && path != "unsafe" {
			imports = append(imports, dep)
		}
	}
	c.prepare(imports)
	in := &extract.Input{
		Fset:    c.fset,
		Sources: sources,
		Rel:     c.rel,
		Own:     func(p *types.Package) bool { return c.ownPath(p.Path()) },
		Module:  pkg.Module.Path,
		Imports: pkg.resolve,
		Fields:  &c.fields,
	}

	// Tests can add methods to the types of the package and so change what its production
	// code means. Then production files get their facts from a check of their own.
	var prod []*ast.File
	for _, f := range files {
		if !isTest(c.fset, f) {
			prod = append(prod, f)
		}
	}
	split := len(prod) > 0 && len(prod) < len(files) && slices.ContainsFunc(files, func(f *ast.File) bool {
		return isTest(c.fset, f) && slices.ContainsFunc(f.Decls, func(d ast.Decl) bool {
			fn, ok := d.(*ast.FuncDecl)
			return ok && fn.Recv != nil
		})
	})
	groups := []group{{files: files, emit: files}}
	if split {
		groups = []group{{files: prod, emit: prod}, {files: files, emit: slices.DeleteFunc(slices.Clone(files), func(f *ast.File) bool { return !isTest(c.fset, f) })}}
	}
	var parts []*facts.Package
	for _, g := range groups {
		size := 0
		for _, f := range g.files {
			size += len(sources[f])
		}
		info := newInfo(size)
		skipped := map[token.Pos]bool{}
		conf := c.config(pkg, func(err error) {
			if te, ok := errors.AsType[types.Error](err); ok {
				key, other := sameToUs(te.Msg)
				if key {
					skipped[te.Pos] = true
				}
				// Only `C.x` has an invalid type without an error of its own, and the compiler knows it.
				// What only skipped elements use counts as unused, which is a soft error.
				if key || other || strings.Contains(te.Msg, "invalid type") || te.Soft && len(skipped) > 0 {
					return
				}
			}
			msgs = append(msgs, c.relative(err.Error()))
		})
		// The error is the first of those that the function above got.
		checked, _ := conf.Check(pkg.path(), c.fset, g.files, info)
		if len(msgs) > 0 {
			return nil, msgs, nil
		}
		if err := c.checkSkipped(g.files, skipped, checked, info); err != nil {
			return nil, []string{c.relative(err.Error())}, nil
		}
		in.Files, in.Emit, in.Types, in.Info = g.files, g.emit, checked, info
		part, err := extract.Package(in)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", pkg.ImportPath, err)
		}
		parts = append(parts, part)
	}
	if split {
		return facts.Merge(parts[0], parts[1]), nil, nil
	}
	return parts[0], nil, nil
}

// newInfo makes room for what the checker says about so many bytes of source. The shares hardly
// differ between projects, and maps that have to grow cost about a tenth of a run.
func newInfo(size int) *types.Info {
	return &types.Info{
		Types:      make(map[ast.Expr]types.TypeAndValue, size/15),
		Uses:       make(map[*ast.Ident]types.Object, size/20),
		Defs:       make(map[*ast.Ident]types.Object, size/110),
		Selections: make(map[*ast.SelectorExpr]*types.Selection, size/130),
		Scopes:     make(map[ast.Node]*types.Scope, size/150),
		Implicits:  make(map[ast.Node]types.Object, size/500),
		Instances:  map[*ast.Ident]types.Instance{}, FileVersions: map[*ast.File]string{},
	}
}

// sameToUs finds the errors about constants that seem equal because their values come from C.
// Constants made from `C.x`, also those of dependencies, have no value here.
func sameToUs(msg string) (key, other bool) {
	return msg == "duplicate key unknown in map literal",
		strings.HasPrefix(msg, "duplicate case ") && strings.Contains(msg, "(constant unknown of type ")
}

// checkSkipped checks the elements of map literals at the given keys. The type checker leaves
// out an element whose key it takes for a repeated one.
func (c *checker) checkSkipped(files []*ast.File, keys map[token.Pos]bool, pkg *types.Package, info *types.Info) error {
	if len(keys) == 0 {
		return nil
	}
	var failed error
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			for _, e := range lit.Elts {
				kv, ok := e.(*ast.KeyValueExpr)
				if !ok || !keys[kv.Key.Pos()] {
					continue
				}
				if lit.Type == nil {
					failed = errors.Join(failed, fmt.Errorf("%s: gokage cannot read a map literal without a type whose keys come from C", c.fset.Position(lit.Pos())))
					continue
				}
				alone := &ast.CompositeLit{Type: lit.Type, Lbrace: lit.Lbrace, Elts: []ast.Expr{kv}, Rbrace: lit.Rbrace}
				failed = errors.Join(failed, types.CheckExpr(c.fset, pkg, kv.Pos(), alone, info))
			}
			return true
		})
	}
	return failed
}

// group is a set of files to check together, and those of them to write facts about.
type group struct{ files, emit []*ast.File }

func isTest(fset *token.FileSet, f *ast.File) bool {
	return strings.HasSuffix(fset.File(f.FileStart).Name(), "_test.go")
}

func (c *checker) ownPath(path string) bool {
	if pkg := c.byPath[path]; pkg != nil {
		return pkg.own()
	}
	base, ok := strings.CutSuffix(path, "_test")
	return ok && c.byPath[base] != nil && c.byPath[base].own()
}

// relative shortens the file names in an error message and gives the one at its start slashes,
// as in the rest of a report.
func (c *checker) relative(msg string) string {
	msg = strings.ReplaceAll(msg, c.p.root+string(filepath.Separator), "")
	name, _, _ := strings.Cut(msg, ":")
	return filepath.ToSlash(name) + msg[len(name):]
}
