// Package program joins the facts of all packages into one graph and answers the questions
// that several rules ask: who uses a symbol, what is public, what can call what.
package program

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
)

// ID is a symbol of the project, an index into Program.Symbols.
type ID int32

// None stands for package initialization or for no symbol.
const None ID = -1

// Program is the whole project.
type Program struct {
	*facts.Program
	Symbols []*Symbol
	ByName  map[string]ID
	Refs    []Ref
	// Packages by import path.
	ByPath map[string]*Package
	// exposed marks types that code outside the project gets from public functions, fields
	// and aliases, wherever they are declared.
	exposed map[ID]bool
	// aliased marks types that a public package hands on under a name of its own.
	aliased map[ID]bool
	// Guessed: nobody has said which packages are public.
	Guessed bool
	private bool
	unseen  *unseen
	// fresh are symbols to give out. Next to each other they are faster to go through.
	fresh []Symbol
}

// Symbol is a declared name.
type Symbol struct {
	ID ID
	// Name is unique in the project: "example.com/m/p.T.Method".
	Name string
	// Decl is nil for a name that something refers to and nothing declares, such as a
	// method that a type gets from its embedded interface.
	Decl *facts.Decl
	Pkg  *Package
	File *facts.File
	// Test marks code that exists for tests.
	Test   bool
	Parent ID
	Type   *facts.Type
	Iface  *facts.Interface
	Body   *facts.Body
	// Forward is set for functions that only call another one.
	Forward *facts.Forward
	// Children are the methods and fields of a type.
	Children []ID
	// In and Out index Program.Refs.
	In, Out []int32
}

// Package is one package with its in-package tests, or an external test package.
type Package struct {
	*facts.Package
	ids []ID
	// TestSupport marks packages that only tests import, or that import "testing" themselves.
	TestSupport bool
	// Public: code outside the project may import the package.
	Public bool
}

// ID translates a key of the package's facts.
func (p *Package) ID(k facts.Key) ID {
	if k == facts.None {
		return None
	}
	return p.ids[k]
}

// Ref is a use of a symbol.
type Ref struct {
	*facts.Ref
	From, To ID
	Pkg      *Package
	// Test marks uses written in test code.
	Test bool
}

// New links the facts.
func New(f *facts.Program) *Program {
	p := &Program{Program: f, ByPath: map[string]*Package{}, unseen: newUnseen(f)}
	for _, fp := range f.Packages {
		p.ByPath[fp.Path] = &Package{Package: fp}
	}
	p.findTestSupport()
	names := 0
	for _, fp := range f.Packages {
		names += len(fp.Decls)
	}
	p.ByName, p.Symbols = make(map[string]ID, names), make([]*Symbol, 0, names)
	for _, fp := range f.Packages {
		p.declare(p.ByPath[fp.Path])
	}
	p.reserve()
	for _, fp := range f.Packages {
		p.link(p.ByPath[fp.Path])
		for _, name := range fp.Names {
			f.Names[name] = true
		}
	}
	return p
}

func (p *Program) symbol(name string) *Symbol {
	id, ok := p.ByName[name]
	if !ok {
		id = ID(len(p.Symbols))
		p.ByName[name] = id
		if len(p.fresh) == 0 {
			p.fresh = make([]Symbol, 1024)
		}
		s := &p.fresh[0]
		p.fresh = p.fresh[1:]
		s.ID, s.Name, s.Parent = id, name, None
		p.Symbols = append(p.Symbols, s)
	}
	return p.Symbols[id]
}

func (p *Program) declare(pkg *Package) {
	pkg.ids = make([]ID, len(pkg.Keys))
	for i, name := range pkg.Keys {
		pkg.ids[i] = p.symbol(name).ID
	}
	for i := range pkg.Decls {
		d := &pkg.Decls[i]
		s := p.Symbols[pkg.ID(d.Key)]
		s.Decl, s.Pkg, s.File = d, pkg, &pkg.Files[d.Pos.File]
		s.Test = s.File.Test || pkg.TestSupport
		s.Parent = pkg.ID(d.Parent)
	}
	for i := range pkg.Types {
		p.Symbols[pkg.ID(pkg.Types[i].Key)].Type = &pkg.Types[i]
	}
	for i := range pkg.Interfaces {
		p.Symbols[pkg.ID(pkg.Interfaces[i].Key)].Iface = &pkg.Interfaces[i]
	}
	for i := range pkg.Bodies {
		p.Symbols[pkg.ID(pkg.Bodies[i].Func)].Body = &pkg.Bodies[i]
	}
	for i := range pkg.Forwards {
		p.Symbols[pkg.ID(pkg.Forwards[i].Func)].Forward = &pkg.Forwards[i]
	}
}

// reserve makes room for the references of each symbol. There are millions of them in a large
// project, and letting each list grow would copy them several times.
func (p *Program) reserve() {
	in, out := make([]int32, len(p.Symbols)), make([]int32, len(p.Symbols))
	total := 0
	for _, pkg := range p.ByPath {
		total += len(pkg.Refs)
		for i := range pkg.Refs {
			in[pkg.ID(pkg.Refs[i].To)]++
			if from := pkg.ID(pkg.Refs[i].From); from != None {
				out[from]++
			}
		}
	}
	p.Refs = make([]Ref, 0, total)
	room := make([]int32, 2*total)
	take := func(n int32) []int32 {
		part := room[:0:n]
		room = room[n:]
		return part
	}
	for i, s := range p.Symbols {
		s.In, s.Out = take(in[i]), take(out[i])
	}
}

func (p *Program) link(pkg *Package) {
	for i := range pkg.Decls {
		if s := p.Symbols[pkg.ID(pkg.Decls[i].Key)]; s.Parent != None {
			parent := p.Symbols[s.Parent]
			parent.Children = append(parent.Children, s.ID)
		}
	}
	for i := range pkg.Refs {
		r := &pkg.Refs[i]
		n := int32(len(p.Refs))
		ref := Ref{Ref: r, From: pkg.ID(r.From), To: pkg.ID(r.To), Pkg: pkg, Test: pkg.IsTest(r.File)}
		p.Refs = append(p.Refs, ref)
		p.Symbols[ref.To].In = append(p.Symbols[ref.To].In, n)
		if ref.From != None {
			p.Symbols[ref.From].Out = append(p.Symbols[ref.From].Out, n)
		}
	}
}

// IsTest tells whether a file of the package exists for tests.
func (p *Package) IsTest(file int32) bool { return p.Files[file].Test || p.TestSupport }

// findTestSupport marks packages of helpers for tests: no production package imports them, and
// they import "testing", the tests of other packages import them, or their directory says so.
// A package that other modules can import needs a name that says so as well: a library has its
// users elsewhere, and its other tests may be the only ones here.
func (p *Program) findTestSupport() {
	for _, pkg := range p.ByPath {
		if base, ok := strings.CutSuffix(pkg.Path, "_test"); ok && p.ByPath[base] != nil {
			pkg.TestSupport = true
		}
		pkg.TestSupport = pkg.TestSupport || pkg.ForTests
	}
	shows := map[*Package]bool{}
	for _, pkg := range p.ByPath {
		shows[pkg] = InExamples(pkg.Files[0].Path)
	}
	for changed := true; changed; {
		changed = false
		prod, test := map[string]bool{}, map[string]bool{}
		for _, pkg := range p.ByPath {
			for _, path := range pkg.Imports {
				if !pkg.TestSupport && !shows[pkg] {
					prod[path] = true
				} else if pkg.TestSupport && pkg.Path != path+"_test" { // the tests of the package itself do not count
					test[path] = true
				}
			}
			for _, path := range pkg.TestImports {
				test[path] = true
			}
		}
		for path, pkg := range p.ByPath {
			if !pkg.TestSupport && !prod[path] &&
				(inTestDir(pkg) || pkg.Name != "main" && (test[path] && (!importable(pkg) || forTests.MatchString(path)) || slices.Contains(pkg.Imports, "testing"))) {
				pkg.TestSupport = true
				changed = true
			}
		}
	}
}

var examples = regexp.MustCompile(`(^|/)_?examples?/`)

// InExamples tells whether a file is there to show how to use the project.
func InExamples(file string) bool { return examples.MatchString(file) }

// forTests finds words for test doubles and tests in the path of a package.
var forTests = regexp.MustCompile(`(?i)test|fake|mock|stub|fixture|fuzz|integration`)

// inTestDir finds directories such as test/e2e, testutil and promqltest. What is not a test
// itself there, commands included, serves tests.
func inTestDir(pkg *Package) bool {
	return slices.ContainsFunc(strings.Split(path.Dir(pkg.Files[0].Path), "/"), func(dir string) bool {
		switch dir {
		case "test", "tests", "e2e", "integration_tests":
			return true
		case "latest", "attest", "contest":
			return false
		}
		return strings.HasPrefix(dir, "testutil") || strings.HasSuffix(dir, "test")
	})
}

// Sorted lists the packages by path.
func (p *Program) Sorted() []*Package {
	out := make([]*Package, 0, len(p.ByPath))
	for _, path := range slices.Sorted(maps.Keys(p.ByPath)) {
		out = append(out, p.ByPath[path])
	}
	return out
}

// Display shortens a symbol for people.
func (p *Program) Display(id ID) string { return p.Short(p.Symbols[id].Name) }

// Short gives the package path of a full name within its module.
func (p *Program) Short(name string) string {
	slash := strings.LastIndexByte(name, '/') + 1
	dot := strings.IndexByte(name[slash:], '.')
	// A dot may belong to the package path, as in "gopkg.in/yaml.v3.Node".
	for dot >= 0 && p.ByPath[name[:slash+dot]] == nil {
		next := strings.IndexByte(name[slash+dot+1:], '.')
		if next < 0 {
			return name
		}
		dot += next + 1
	}
	if dot < 0 {
		return name
	}
	return p.PackageName(name[:slash+dot]) + name[slash+dot:]
}

// PackageName is the path of a package within its module; the package at the root of the
// module goes by its name.
func (p *Program) PackageName(path string) string {
	pkg := p.ByPath[path]
	if pkg == nil {
		return path
	}
	if rest, ok := strings.CutPrefix(path, pkg.Module+"/"); ok {
		return rest
	}
	return pkg.Name
}

// At is where a symbol is declared.
func (p *Program) At(id ID) diag.Location { return Place(p.Symbols[id].Pkg, p.Symbols[id].Decl.Pos) }

// Place turns a position of the facts into a location.
func Place(pkg *Package, pos facts.Pos) diag.Location {
	return diag.Location{File: pkg.Files[pos.File].Path, Line: int(pos.Line), Column: int(pos.Column),
		EndLine: int(pos.EndLine), EndColumn: int(pos.EndColumn)}
}

// Handwritten tells whether the symbol is production code that people maintain.
func (s *Symbol) Handwritten() bool {
	return s.Decl != nil && !s.Test && !s.File.Generated && !s.File.Copied
}

// Internal tells whether only the surrounding directories may import a package.
func Internal(pkgPath string) bool {
	return slices.Contains(strings.Split(pkgPath, "/"), "internal")
}

// CanImport tells whether code of package from may import package to: the rules for internal
// packages allow it, and no import cycle appears.
func (p *Program) CanImport(from, to string) bool {
	if from == to {
		return true
	}
	target := p.ByPath[to]
	if target == nil || target.Name == "main" || target.TestSupport && !p.ByPath[from].TestSupport {
		return false
	}
	if i := strings.LastIndex("/"+to+"/", "/internal/"); i >= 0 {
		parent := to[:max(i-1, 0)]
		if from != parent && !strings.HasPrefix(from, parent+"/") {
			return false
		}
	}
	if p.ByPath[from].Module != target.Module && !p.importsModule(p.ByPath[from].Module, target.Module) {
		return false
	}
	return !p.reaches(to, from)
}

func (p *Program) importsModule(from, to string) bool {
	for _, pkg := range p.ByPath {
		if pkg.Module != from {
			continue
		}
		for _, path := range pkg.Imports {
			if dep := p.ByPath[path]; dep != nil && dep.Module == to {
				return true
			}
		}
	}
	return false
}

// reaches tells whether package from imports package to, directly or not.
func (p *Program) reaches(from, to string) bool {
	seen := map[string]bool{}
	for stack := []string{from}; len(stack) > 0; {
		pkg := p.ByPath[stack[len(stack)-1]]
		stack = stack[:len(stack)-1]
		if pkg == nil {
			continue
		}
		for _, path := range pkg.Imports {
			if !seen[path] {
				seen[path] = true
				stack = append(stack, path)
			}
		}
	}
	return seen[to]
}

// SharedDir is a directory for a package that all the given ones can import and nobody else: the
// closest one above them, or its internal directory.
func SharedDir(paths []string) string {
	dir := paths[0]
	for _, other := range paths[1:] {
		for dir != "." && other != dir && !strings.HasPrefix(other, dir+"/") {
			dir = path.Dir(dir)
		}
	}
	if !Internal(dir) {
		dir = path.Join(dir, "internal")
	}
	return dir
}
