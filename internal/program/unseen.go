package program

import (
	"go/token"
	"slices"
	"sync"

	"github.com/PfauLabs/gokage/internal/facts"
)

// unseen answers which symbols the files outside the facts may use.
type unseen struct {
	// templates holds the names in template files and in string literals that look like one.
	templates map[string]bool
	linked    map[string]bool
	// files lists the places of the unchecked files with a name in Program.Unchecked.
	files map[string][]int
	// imports holds what unchecked files import, by the package they are in.
	imports map[string][]string
	// reach caches the packages that a file can get values from. Rules ask at the same time.
	reach map[int]map[string]bool
	mu    sync.Mutex
}

func newUnseen(f *facts.Program) *unseen {
	u := &unseen{templates: map[string]bool{}, linked: map[string]bool{}, files: map[string][]int{}, imports: map[string][]string{}, reach: map[int]map[string]bool{}}
	for name := range f.TemplateNames {
		u.templates[name] = true
	}
	for _, pkg := range f.Packages {
		for _, name := range pkg.Names {
			u.templates[name] = true
		}
		for _, name := range pkg.Linked {
			u.linked[name] = true
		}
	}
	for i := range f.Unchecked {
		file := &f.Unchecked[i]
		for _, name := range file.Names {
			u.files[name] = append(u.files[name], i)
		}
		u.imports[file.Package] = append(u.imports[file.Package], file.Imports...)
	}
	return u
}

// UsedUnseen tells whether a file that the facts do not cover holds the name of the symbol
// and can use it. A template gets at exported methods and fields. A Go file sees its own
// package, the packages it imports, and the members of all types that come with these.
func (p *Program) UsedUnseen(s *Symbol) bool {
	name := s.Decl.Name
	exported, member := token.IsExported(name), s.Parent != None
	if p.unseen.linked[s.Name] || member && exported && p.unseen.templates[name] {
		return true
	}
	return slices.ContainsFunc(p.unseen.files[name], func(i int) bool {
		file := &p.Unchecked[i]
		switch {
		case file.Package == s.Pkg.Path && (file.Name == "" || file.Name == s.Pkg.Name):
			return true
		case !exported:
			return false
		case member:
			return p.unseenReach(i)[s.Pkg.Path]
		}
		return slices.Contains(file.Imports, s.Pkg.Path)
	})
}

func (p *Program) unseenReach(i int) map[string]bool {
	p.unseen.mu.Lock()
	defer p.unseen.mu.Unlock()
	if known, ok := p.unseen.reach[i]; ok {
		return known
	}
	seen := map[string]bool{}
	for stack := slices.Clone(p.Unchecked[i].Imports); len(stack) > 0; {
		path := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[path] {
			continue
		}
		seen[path] = true
		if pkg := p.ByPath[path]; pkg != nil {
			stack = append(stack, pkg.Imports...)
		}
		stack = append(stack, p.unseen.imports[path]...)
	}
	p.unseen.reach[i] = seen
	return seen
}
