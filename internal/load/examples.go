package load

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

var (
	goFence    = regexp.MustCompile("^\\s*(?:>\\s*)?(?:```+|~~~+)\\s*\\{?\\.?(?i:go|golang)\\b")
	importSpec = regexp.MustCompile(`^\s*(?:import\s+)?(?:([\w.]+)\s+)?"([^"\s]+)"\s*(?://.*)?$`)
	importWord = regexp.MustCompile(`^\s*import\b`)
	ofPackage  = regexp.MustCompile(`(^|[^\w.])([a-zA-Z]\w*)\.([A-Z]\w*)`)
	declares   = regexp.MustCompile(`([\w, ]+?)\s*:=|\bvar\s+(\w+)|[(,]\s*(\w+)\s+[*\[\]\w.]+\s*[,)]`)
	goText     = regexp.MustCompile("(?m)\"(?:[^\"\\\\\n]|\\\\.)*\"|'(?:[^'\\\\\n]|\\\\.)*'|`[^`]*`|//.*$")
	notNewline = regexp.MustCompile(`[^\n]`)
	// notReal finds examples of how it was, how it is wrong and how it may look one day.
	notReal = regexp.MustCompile(`(?i)//.*\b(old|before|bad|wrong|deprecated|removed|previous(ly)?|legacy|incorrect|don't|avoid|v\d)\b|❌|🚫`)
	// toBeMade finds texts about code that the reader writes.
	toBeMade  = regexp.MustCompile(`(?i)(^|[/_-])(add(ing)?|creat(e|ing)|writ(e|ing)|contribut\w*|extend\w*|custom|integration|develop\w*|test(ing)?|agents?|claude|copilot[\w-]*|cursor\w*)([/_.-]|$)`)
	generates = regexp.MustCompile(`(?m)^//go:generate\s`)
)

// example is a use of a package of the project in the documentation.
type example struct {
	path, name, at string
	line, col      int
	// imported: the block itself has the import, so no other package of this name is meant.
	imported bool
}

// examples finds Go code in a text that imports a package of the project and uses a name that the package
// does not have, or imports a package that is not there.
func (d *docReader) examples(rel string, lines []string, add func(kind facts.OfferKind, command, text string, line, col int)) {
	if guides.MatchString(rel) || toBeMade.MatchString(rel) {
		return
	}
	imports, variables := map[string]string{}, map[string]bool{}
	var uses []example
	for i := 0; i < len(lines); i++ {
		if !fence.MatchString(lines[i]) {
			continue
		}
		start := i + 1
		end := start + blockEnd(lines[start:])
		isGo := goFence.MatchString(lines[i])
		i = end
		if !isGo || slices.ContainsFunc(lines[start:end], notReal.MatchString) || slices.ContainsFunc(lines[max(0, start-4):start], notNowHere.MatchString) {
			continue
		}
		imported := slices.ContainsFunc(lines[start:end], importWord.MatchString)
		if imported {
			imports = map[string]string{} // a program of its own
		}
		// Without texts and remarks. A text may go over several lines.
		code := strings.Split(goText.ReplaceAllStringFunc(strings.Join(lines[start:end], "\n"), func(s string) string { return notNewline.ReplaceAllString(s, " ") }), "\n")
		for n := start; n < end; n++ {
			l, code := lines[n], code[n-start]
			if m := importSpec.FindStringSubmatchIndex(l); m != nil {
				target := l[m[4]:m[5]]
				dir := d.dirOf(target)
				if dir == "" {
					continue
				}
				pkg := d.exports(target, dir)
				if pkg == nil {
					if inner := strings.TrimPrefix(dir, d.root); !exists(dir) && !yours.MatchString(filepath.ToSlash(inner)) {
						add(facts.OfferImport, "import", target, n, m[4])
					}
					continue
				}
				name := pkg.name
				if m[2] >= 0 {
					name = l[m[2]:m[3]]
				}
				imports[name] = target
				continue
			}
			for _, m := range declares.FindAllStringSubmatch(code, -1) {
				for _, names := range m[1:] {
					for name := range strings.FieldsFuncSeq(names, func(r rune) bool { return r == ',' || r == ' ' }) {
						variables[name] = true
					}
				}
			}
			for _, m := range ofPackage.FindAllStringSubmatchIndex(code, -1) {
				if target := imports[code[m[4]:m[5]]]; target != "" {
					uses = append(uses, example{path: target, at: code[m[4]:m[5]], name: code[m[6]:m[7]], line: n, col: m[4], imported: imported})
				}
			}
		}
	}
	for _, u := range uses {
		pkg := d.exports(u.path, d.dirOf(u.path))
		if variables[u.at] || yours.MatchString(u.name) || pkg.names == nil || pkg.names[u.name] || pkg.members[u.name] || !u.imported && d.namesake(pkg.name, u.name) {
			continue
		}
		add(facts.OfferExample, u.path, u.at+"."+u.name, u.line, u.col)
	}
}

// namesake tells whether another package with the same name has what an example uses.
func (d *docReader) namesake(pkg, name string) bool {
	for target := range d.mains {
		if path.Base(target) == pkg {
			if other := d.exports(target, d.dirOf(target)); other != nil && other.names[name] {
				return true
			}
		}
	}
	return false
}

var notNowHere = regexp.MustCompile(`(?i)\b(old|before|instead of|deprecated|previously|legacy|proposed|planned|roadmap|coming soon|not yet|would look)\b|❌|🚫`)

// dirOf gives the directory of a package in one of the modules of the project, "" for others.
func (d *docReader) dirOf(target string) string {
	module := d.moduleOf(target)
	if module == "" {
		return ""
	}
	return filepath.Join(d.modules[module], filepath.FromSlash(strings.TrimPrefix(target, module)))
}

// exported is what a package has for others. The names are nil if a part of it may be made by a tool: the
// package is not in the build, which would have missed that part.
type exported struct {
	name  string
	names map[string]bool
	// members are the fields and methods of a type with the name of the package. In a text about that
	// type, request.Messages belongs to a variable.
	members map[string]bool
}

// exports reads the names that the files of a directory declare, for all systems. It returns nil if there is
// no Go file.
func (d *docReader) exports(target, dir string) *exported {
	if out, ok := d.packages[dir]; ok {
		return out
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		files = nil
	}
	var out *exported
	_, complete := d.mains[target]
	generated := false // a part of it may be
	for _, file := range files {
		generated = generated || strings.HasSuffix(file.Name(), ".proto")
		if !strings.HasSuffix(file.Name(), ".go") || strings.HasSuffix(file.Name(), "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), file.Name(), src, parser.SkipObjectResolution)
		if err != nil || f.Name.Name == "main" && out != nil {
			continue
		}
		if out == nil {
			out = &exported{names: map[string]bool{}, members: map[string]bool{}}
		}
		out.name = f.Name.Name
		generated = generated || generates.Match(src)
		for _, decl := range f.Decls {
			for _, name := range topLevel(decl) {
				out.names[name.Name] = true
			}
			for _, name := range membersOf(decl, f.Name.Name) {
				out.members[name.Name] = true
			}
		}
	}
	if out != nil && !complete && generated {
		out.names = nil
	}
	if out != nil && out.name == "main" {
		out.name = path.Base(filepath.ToSlash(dir))
	}
	d.packages[dir] = out
	return out
}

// topLevel gives the names of functions, types and values in a declaration.
func topLevel(decl ast.Decl) []*ast.Ident {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		if d.Recv == nil {
			return []*ast.Ident{d.Name}
		}
	case *ast.GenDecl:
		var out []*ast.Ident
		for _, spec := range d.Specs {
			switch spec := spec.(type) {
			case *ast.TypeSpec:
				out = append(out, spec.Name)
			case *ast.ValueSpec:
				out = append(out, spec.Names...)
			}
		}
		return out
	}
	return nil
}

// membersOf gives the methods or fields of a type that a declaration has. Upper and lower case are the same.
func membersOf(decl ast.Decl, of string) []*ast.Ident {
	var out []*ast.Ident
	switch d := decl.(type) {
	case *ast.FuncDecl:
		if d.Recv != nil && len(d.Recv.List) == 1 {
			t := d.Recv.List[0].Type
			if star, ok := t.(*ast.StarExpr); ok {
				t = star.X
			}
			if id, ok := t.(*ast.Ident); ok && strings.EqualFold(id.Name, of) {
				out = append(out, d.Name)
			}
		}
	case *ast.GenDecl:
		for _, spec := range d.Specs {
			t, ok := spec.(*ast.TypeSpec)
			if !ok || !strings.EqualFold(t.Name.Name, of) {
				continue
			}
			if fields, ok := t.Type.(*ast.StructType); ok {
				for _, f := range fields.Fields.List {
					out = append(out, f.Names...)
				}
			}
		}
	}
	return out
}
