package load

import (
	"cmp"
	"go/parser"
	"go/scanner"
	"go/token"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/PfauLabs/gokage/internal/facts"
)

var (
	asmSymbol      = regexp.MustCompile(`·(\w+)`)
	templateAction = regexp.MustCompile(`(?s)\{\{.*?\}\}`)
	identifier     = regexp.MustCompile(`[A-Za-z_]\w*`)
	word           = regexp.MustCompile("[\"`]([A-Za-z][\\w.-]*)[\"`]")
	moduleLine     = regexp.MustCompile(`(?m)^module\s+"?([^\s"]+)`)
)

// unchecked reads the files that the facts do not cover: Go files of other build
// configurations and of modules of their own, assembly and templates. It adds the names in
// them to the program.
func (p *project) unchecked(tree []*treeFile, analyzed map[string]bool, prog *facts.Program) {
	declared := map[string]bool{}
	for _, pkg := range prog.Packages {
		for _, d := range pkg.Decls {
			declared[d.Name] = true
		}
	}
	importPath := p.importPaths(tree)
	prog.Names, prog.TemplateNames, prog.UncheckedTexts = map[string]bool{}, map[string]bool{}, map[string]bool{}
	var mu sync.Mutex
	forEach(tree, func(f *treeFile) {
		if analyzed[f.path] {
			return
		}
		var collect func([]byte, func(string))
		ext := strings.ToLower(filepath.Ext(f.path))
		switch ext {
		case ".go":
			collect = goNames
		case ".s":
			collect = asmNames
		case ".tmpl", ".gotmpl", ".tpl", ".gohtml", ".html", ".htm", ".txt", ".md", ".yaml", ".yml", ".json", ".xml", ".sh":
			collect = templateNames
		default:
			return
		}
		src, err := os.ReadFile(f.path)
		if err != nil {
			return // unreadable files were not analyzed by anybody
		}
		found := map[string]bool{}
		collect(src, func(name string) { found[name] = true })
		file := facts.UncheckedFile{Package: importPath(filepath.Dir(f.path))}
		for name := range found {
			if declared[name] {
				file.Names = append(file.Names, name)
			}
		}
		slices.Sort(file.Names)
		texts := map[string]bool{}
		if ext == ".go" && !strings.HasSuffix(f.path, "_test.go") {
			goTexts(src, func(text string) { texts[text] = true })
		}
		if ext == ".go" {
			file.Name, file.Imports = header(src)
		}
		mu.Lock()
		defer mu.Unlock()
		maps.Copy(prog.Names, found)
		maps.Copy(prog.UncheckedTexts, texts)
		switch ext {
		case ".go", ".s":
			prog.Unchecked = append(prog.Unchecked, file)
		default:
			maps.Copy(prog.TemplateNames, found)
		}
	})
	slices.SortFunc(prog.Unchecked, func(a, b facts.UncheckedFile) int {
		return cmp.Or(cmp.Compare(a.Package, b.Package), cmp.Compare(a.Name, b.Name), slices.Compare(a.Names, b.Names), slices.Compare(a.Imports, b.Imports))
	})
}

// importPaths gives the function that names the package in a directory, after the closest
// go.mod above it. Vendored packages have their real names.
func (p *project) importPaths(tree []*treeFile) func(dir string) string {
	modules := map[string]string{}
	for _, f := range tree {
		if filepath.Base(f.path) != "go.mod" {
			continue
		}
		if src, err := p.overlay.read(f.path); err == nil {
			if m := moduleLine.FindSubmatch(src); m != nil {
				modules[filepath.Dir(f.path)] = string(m[1])
			}
		}
	}
	return func(dir string) string {
		rest := ""
		for at := dir; ; at = filepath.Dir(at) {
			if module, ok := modules[at]; ok {
				return path.Join(module, rest)
			}
			if at == p.root || at == filepath.Dir(at) {
				return rest // below no go.mod, as in a workspace
			}
			base := filepath.Base(at)
			if base == "vendor" {
				return rest
			}
			rest = path.Join(base, rest)
		}
	}
}

// header reads the package clause and the imports.
func header(src []byte) (name string, imports []string) {
	file, err := parser.ParseFile(token.NewFileSet(), "", src, parser.ImportsOnly)
	if file == nil || file.Name == nil || err != nil && len(file.Imports) == 0 {
		return "", nil
	}
	for _, spec := range file.Imports {
		imports = append(imports, strings.Trim(spec.Path.Value, "`\""))
	}
	return file.Name.Name, imports
}

func goNames(src []byte, add func(string)) {
	fset := token.NewFileSet()
	var s scanner.Scanner
	s.Init(fset.AddFile("", -1, len(src)), src, nil, 0)
	for {
		switch _, tok, lit := s.Scan(); tok {
		case token.EOF:
			return
		case token.IDENT:
			add(lit)
		}
	}
}

// goTexts finds the string literals that consist of one word, such as the name of a flag.
func goTexts(src []byte, add func(string)) {
	for _, m := range word.FindAllSubmatch(src, -1) {
		add(string(m[1]))
	}
}

func asmNames(src []byte, add func(string)) {
	for _, m := range asmSymbol.FindAllSubmatch(src, -1) {
		add(string(m[1]))
	}
}

func templateNames(src []byte, add func(string)) {
	for _, action := range templateAction.FindAll(src, -1) {
		for _, name := range identifier.FindAll(action, -1) {
			add(string(name))
		}
	}
}
