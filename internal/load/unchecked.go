package load

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/parser"
	"go/scanner"
	"go/token"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/PfauLabs/gokage/internal/facts"
)

var (
	asmSymbol      = regexp.MustCompile(`·(\w+)`)
	templateAction = regexp.MustCompile(`(?s)\{\{.*?\}\}`)
	identifier     = regexp.MustCompile(`[A-Za-z_]\w*`)
	word           = regexp.MustCompile("[\"`]([A-Za-z][\\w.-]*)[\"`]")
	moduleLine     = regexp.MustCompile(`(?m)^module\s+"?([^\s"]+)`)
)

// scanned is what a file that the facts do not cover says.
type scanned struct {
	// Names holds identifiers, Texts the string literals of one word in a Go file that is no test.
	Names, Texts []string
	// Package and Imports stand at the top of a Go file.
	Package string
	Imports []string
}

func isScanned(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".go", ".s", ".tmpl", ".gotmpl", ".tpl", ".gohtml", ".html", ".htm", ".txt", ".md", ".yaml", ".yml", ".json", ".xml", ".sh":
		return true
	}
	return false
}

func scan(name string, src []byte) scanned {
	var out scanned
	found := map[string]bool{}
	add := func(name string) { found[name] = true }
	switch strings.ToLower(filepath.Ext(name)) {
	case ".go":
		goNames(src, add)
		out.Package, out.Imports = header(src)
		if !strings.HasSuffix(name, "_test.go") {
			texts := map[string]bool{}
			goTexts(src, func(text string) { texts[text] = true })
			out.Texts = slices.Sorted(maps.Keys(texts))
		}
	case ".s":
		asmNames(src, add)
	default:
		templateNames(src, add)
	}
	out.Names = slices.Sorted(maps.Keys(found))
	return out
}

// unchecked reads the files that the facts do not cover: Go files of other build
// configurations and of modules of their own, assembly and templates. It adds the names in
// them to the program.
func (p *project) unchecked(tree []*treeFile, analyzed map[string]bool, prog *facts.Program) error {
	var files []*treeFile
	h := sha256.New()
	fmt.Fprintf(h, "unchecked %d\n", facts.Version)
	for _, f := range tree {
		if !analyzed[f.path] && isScanned(f.path) && f.sum != [sha256.Size]byte{} { // else unreadable, and not analyzed by anybody
			files = append(files, f)
			fmt.Fprintf(h, "%s %x\n", filepath.Base(f.path), f.sum)
		}
	}
	key := hex.EncodeToString(h.Sum(nil)[:16])
	var known []scanned
	if !p.store.get(key, &known) || len(known) != len(files) {
		known = make([]scanned, len(files))
		places := map[*treeFile]*scanned{}
		for i, f := range files {
			places[f] = &known[i]
		}
		var moved atomic.Bool
		forEach(files, func(f *treeFile) {
			src, known, err := p.read(f.path)
			if err != nil || !known && sha256.Sum256(src) != f.sum {
				moved.Store(true)
			}
			*places[f] = scan(f.path, src)
		})
		if !moved.Load() {
			if err := p.store.put(key, &known); err != nil {
				return err
			}
		}
	}

	declared := map[string]bool{}
	for _, pkg := range prog.Packages {
		for _, d := range pkg.Decls {
			declared[d.Name] = true
		}
	}
	importPath := p.importPaths(tree)
	prog.Names, prog.TemplateNames, prog.UncheckedTexts = map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i, f := range files {
		s := &known[i]
		for _, name := range s.Names {
			prog.Names[name] = true
		}
		for _, text := range s.Texts {
			prog.UncheckedTexts[text] = true
		}
		switch strings.ToLower(filepath.Ext(f.path)) {
		case ".go", ".s":
			names := slices.DeleteFunc(s.Names, func(name string) bool { return !declared[name] })
			prog.Unchecked = append(prog.Unchecked, facts.UncheckedFile{Package: importPath(filepath.Dir(f.path)), Name: s.Package, Names: names, Imports: s.Imports})
		default:
			for _, name := range s.Names {
				prog.TemplateNames[name] = true
			}
		}
	}
	slices.SortFunc(prog.Unchecked, func(a, b facts.UncheckedFile) int {
		return cmp.Or(cmp.Compare(a.Package, b.Package), cmp.Compare(a.Name, b.Name), slices.Compare(a.Names, b.Names), slices.Compare(a.Imports, b.Imports))
	})
	return nil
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
