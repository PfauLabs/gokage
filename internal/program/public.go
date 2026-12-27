package program

import (
	"go/token"
	"path"
	"strings"
)

// API says which packages code outside the project may import.
type API struct {
	// Mode is "auto", "none" or "all"; empty means that Listed decides.
	Mode string
	// Listed matches the directory of a package, relative to the root of the project.
	Listed func(dir string) bool
}

// MarkPublic decides which packages are public. Nothing in a module says whether others import
// it, and code that looks unused may be what they need. So every package that they can import
// counts, unless the configuration knows better.
func (p *Program) MarkPublic(api API) {
	p.Guessed = api.Mode == "auto"
	for _, pkg := range p.ByPath {
		if pkg.Name == "main" || pkg.TestSupport || Internal(pkg.Path) {
			continue
		}
		switch api.Mode {
		case "none":
		case "all":
			pkg.Public = true
		case "auto":
			pkg.Public = fetchable(pkg.Module)
		default:
			pkg.Public = api.Listed(path.Dir(pkg.Files[0].Path))
		}
	}
	p.expose()
}

// importable tells whether another module can import the package.
func importable(pkg *Package) bool {
	return pkg.Name != "main" && !Internal(pkg.Path) && fetchable(pkg.Module)
}

// Private gives the same program without a public API.
func (p *Program) Private() *Program {
	private := *p
	private.private = true
	return &private
}

// fetchable tells whether the go command could download a module by its path: the first part has
// to be the name of a host.
func fetchable(module string) bool {
	host, _, _ := strings.Cut(module, "/")
	return strings.Contains(host, ".")
}

// expose follows the types that public declarations hand out.
func (p *Program) expose() {
	p.exposed, p.aliased = map[ID]bool{}, map[ID]bool{}
	for _, s := range p.Symbols {
		if s.Decl != nil && s.Decl.Alias && p.IsPublic(s) {
			for _, k := range s.Decl.Exposes {
				p.aliased[s.Pkg.ID(k)] = true
			}
		}
	}
	var stack []ID
	follow := func(s *Symbol) {
		for _, k := range s.Decl.Exposes {
			if id := s.Pkg.ID(k); !p.exposed[id] {
				p.exposed[id] = true
				stack = append(stack, id)
			}
		}
	}
	for _, s := range p.Symbols {
		if p.IsPublic(s) {
			follow(s)
		}
	}
	for len(stack) > 0 {
		s := p.Symbols[stack[len(stack)-1]]
		stack = stack[:len(stack)-1]
		if s.Decl == nil {
			continue
		}
		follow(s)
		for _, id := range s.Children {
			if child := p.Symbols[id]; child.Decl != nil && token.IsExported(child.Decl.Name) {
				follow(child)
			}
		}
	}
}

// Exported tells whether code of other packages can name the symbol.
func (p *Program) Exported(s *Symbol) bool {
	return token.IsExported(s.Decl.Name) && (s.Parent == None || p.Symbols[s.Parent].Decl == nil || p.Exported(p.Symbols[s.Parent]))
}

// IsPublic tells whether code outside the project may use the symbol.
func (p *Program) IsPublic(s *Symbol) bool {
	if s.Decl == nil || p.private {
		return false
	}
	if s.Parent != None && p.exposed[s.Parent] && token.IsExported(s.Decl.Name) {
		return true
	}
	return s.Pkg.Public && p.Exported(s) || p.aliased[s.ID]
}
