// Package extract reads a type-checked package and writes down its facts. Together with
// package load it is the only code that knows about syntax trees and types.
package extract

import (
	"bytes"
	"go/ast"
	"go/build"
	"go/build/constraint"
	"go/constant"
	"go/token"
	"go/types"
	"io"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/PfauLabs/gokage/internal/facts"
)

// Input is a checked package.
type Input struct {
	Fset *token.FileSet
	// Files were checked together; facts are written about Emit, some or all of them.
	Files, Emit []*ast.File
	Sources     map[*ast.File][]byte
	Types       *types.Package
	Info        *types.Info
	Module      string
	// Rel makes a file name relative to the project.
	Rel func(string) string
	// Own tells whether a package belongs to the project.
	Own func(*types.Package) bool
	// Imports resolves an import path as written.
	Imports func(string) string
	// Fields keeps the names of the fields of imported packages for the next extraction.
	Fields *sync.Map
}

type builder struct {
	*Input
	out  *facts.Package
	keys map[string]facts.Key
	// foreign holds the index of each name in out.Foreign.
	foreign map[string]int32
	fields  map[*types.Package]map[*types.Var]string
	// symbols remembers the answers of symbol.
	symbols map[types.Object]string
	files   map[*token.File]*source
	// written finds a call by the place that the SSA form keeps: its opening parenthesis, or
	// the word "go" or "defer".
	written   map[token.Pos]*ast.CallExpr
	isMade    map[facts.Key]bool
	mentioned map[facts.Mention]bool
	// atoms and shapes find what is in out.Atoms and out.Shapes already.
	atoms  map[string]int32
	shapes map[uint64]int32
}

// source is a file that facts are written about.
type source struct {
	index int32
	ast   *ast.File
	tok   *token.File
	text  []byte
	test  bool
	// generated files take part in the graph and get no findings.
	generated bool
	// docs holds the doc comments of functions.
	docs map[*ast.CommentGroup]bool
	// said holds for a line the comments above and beside it.
	said map[int]string
}

// Package extracts the facts of in.Emit.
func Package(in *Input) (*facts.Package, error) {
	b := &builder{
		Input:     in,
		out:       &facts.Package{Path: in.Types.Path(), Name: in.Types.Name(), Module: in.Module},
		keys:      map[string]facts.Key{},
		foreign:   map[string]int32{},
		atoms:     map[string]int32{},
		shapes:    map[uint64]int32{},
		fields:    map[*types.Package]map[*types.Var]string{},
		symbols:   map[types.Object]string{},
		files:     map[*token.File]*source{},
		written:   map[token.Pos]*ast.CallExpr{},
		isMade:    map[facts.Key]bool{},
		mentioned: map[facts.Mention]bool{},
	}
	var sources []*source
	for i, f := range in.Emit {
		tok := in.Fset.File(f.FileStart)
		s := &source{index: int32(i), ast: f, tok: tok, text: in.Sources[f],
			test: strings.HasSuffix(tok.Name(), "_test.go"), generated: isGenerated(f),
			docs: map[*ast.CommentGroup]bool{}}
		b.files[tok] = s
		sources = append(sources, s)
		b.out.Files = append(b.out.Files, facts.File{Path: in.Rel(tok.Name()), Test: s.test, Generated: s.generated,
			Constrained: constrained(f, tok.Name()), Copied: copied(f, in.Module), Go: in.Info.FileVersions[f], Comments: b.comments(s)})
	}
	// "Package bits is a copy of ..." speaks for all files.
	if slices.ContainsFunc(in.Files, func(f *ast.File) bool { return namesSource(f.Doc.Text()) }) {
		for i := range b.out.Files {
			b.out.Files[i].Copied = true
		}
	}
	b.out.ForTests = slices.ContainsFunc(in.Files, func(f *ast.File) bool {
		text := f.Doc.Text()
		return strings.HasPrefix(text, "Package ") && !strings.HasSuffix(in.Fset.File(f.FileStart).Name(), "_test.go") && forTests.MatchString(text)
	})
	b.imports(sources)
	for _, s := range sources {
		b.decls(s)
	}
	for _, s := range sources {
		b.refs(s)
		b.channels(s)
		b.registered(s)
		b.contextKeys(s)
		b.tests(s)
	}
	b.types(sources)
	b.asked(sources)
	if err := b.flow(sources); err != nil {
		return nil, err
	}
	for _, s := range sources {
		if !s.test {
			b.settings(s)
		}
		if !s.test && !s.generated {
			b.bodies(s)
			b.forwards(s)
			b.drops(s)
			b.answersOn(s)
			b.fieldwise(s)
			b.metrics(s)
			b.data(s)
		}
	}
	b.names(sources)
	return b.out, nil
}

var generatedNote = regexp.MustCompile(`(?i)\bgenerated\b[^\n]*\bdo not (edit|modify)\b`)

// isGenerated: many tools do not write the line as the go command wants it, as in "Generated
// code, do not edit".
func isGenerated(f *ast.File) bool {
	return ast.IsGenerated(f) || fromGrammar(f) || slices.ContainsFunc(f.Comments, func(g *ast.CommentGroup) bool {
		return g.End() < f.Package && generatedNote.MatchString(g.Text())
	})
}

// fromGrammar finds what goyacc and ragel write: it begins with the line of the grammar that it comes from.
func fromGrammar(f *ast.File) bool {
	return len(f.Comments) > 0 && f.Comments[0].Pos() < f.Package && grammarLine.MatchString(f.Comments[0].List[0].Text)
}

var grammarLine = regexp.MustCompile(`^//line \S+\.(y|rl):\d+`)

// contains tells whether a tree has a node like this.
func contains(root ast.Node, is func(ast.Node) bool) bool {
	for n := range ast.Preorder(root) {
		if is(n) {
			return true
		}
	}
	return false
}

// copiedFrom wants a URL, a module path or a package of the standard library after the words:
// "keeps a copy of the database" is no origin. The source tree of Go is one.
var copiedFrom = regexp.MustCompile(`(?i)\b((copied|copy|forked|fork|vendored|ported|port|adapted|taken?|derived|borrowed)\s+(verbatim\s+)?(from|of)|based on)\s[^.]{0,40}\b` +
	`(https?://|[\w-]+\.[a-z]+/\w|(archive|cmd|compress|container|crypto|database|debug|encoding|go|hash|html|image|index|internal|log|math|net|os|regexp|runtime|sync|testing|text)/[a-z])` +
	`|\bcopy of (the|a) (file|package)\b[^.]{0,60}\$?GOROOT\b|\bpackage \w+ (is|contains|has|holds) a (\w+ )?copy of (the )?(old|previous|former|v\d)\b`)

// copied tells whether the comments above the imports name another project as the source.
func copied(f *ast.File, module string) bool {
	top := f.Name.End()
	if len(f.Decls) > 0 {
		if d, ok := f.Decls[0].(*ast.GenDecl); ok && d.Tok == token.IMPORT {
			top = d.Pos()
		}
	}
	return slices.ContainsFunc(f.Comments, func(g *ast.CommentGroup) bool {
		if g.Pos() > top {
			return false
		}
		text := g.Text()
		return namesSource(text) || strings.Contains(text, "The Go Authors") && !strings.HasPrefix(module, "golang.org/")
	})
}

func namesSource(comment string) bool {
	text := strings.Join(strings.Fields(comment), " ")
	return copiedFrom.MatchString(strings.ReplaceAll(text, "copy of the License", "")) // of the Apache header
}

var forTests = regexp.MustCompile(`(?i)\btests?-only\b|\b(for|in|by)\s+(unit\s+)?tests?\s+only\b|\bonly\s+(used\s+)?(for|in|by)\s+(the\s+)?(unit\s+)?test(s|ing)\b`)

// constrained tells whether the build configuration decides about the file.
func constrained(f *ast.File, name string) bool {
	for _, g := range f.Comments {
		if g.Pos() > f.Package {
			break
		}
		for _, c := range g.List {
			if constraint.IsGoBuild(c.Text) {
				return true
			}
		}
	}
	// With no system at all, only files whose name asks for one are left out.
	none := build.Context{GOOS: "none", GOARCH: "none", Compiler: "gc", CgoEnabled: true,
		OpenFile: func(string) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("package p")), nil }}
	ok, err := none.MatchFile(filepath.Dir(name), filepath.Base(name))
	return err == nil && !ok
}

func (b *builder) imports(sources []*source) {
	prod, test := map[string]bool{}, map[string]bool{}
	for _, s := range sources {
		into := prod
		if s.test {
			into = test
		}
		for _, spec := range s.ast.Imports {
			into[b.Imports(strings.Trim(spec.Path.Value, "`\""))] = true
		}
	}
	for path := range prod {
		delete(test, path)
	}
	b.out.Imports = slices.Sorted(maps.Keys(prod))
	b.out.TestImports = slices.Sorted(maps.Keys(test))
}

// key gives the symbol an index in the facts; the empty symbol is None.
func (b *builder) key(symbol string) facts.Key {
	if symbol == "" {
		return facts.None
	}
	return intern(b.keys, &b.out.Keys, symbol)
}

// typeKey is the key of a declared type, None for no type and for one of another module.
func (b *builder) typeKey(t *types.Named) facts.Key {
	if t == nil {
		return facts.None
	}
	return b.key(b.symbol(t.Obj()))
}

// intern gives a value its place in a list that holds each value once.
func intern[V comparable, I ~int32](index map[V]I, list *[]V, value V) I {
	i, ok := index[value]
	if !ok {
		i = I(len(*list))
		index[value] = i
		*list = append(*list, value)
	}
	return i
}

// symbol names an object of the project the same way in every variant of its package. It is
// empty for objects of other modules, for locals, `init` and `_`.
func (b *builder) symbol(o types.Object) string {
	name, ok := b.symbols[o]
	if !ok {
		name = b.nameOf(o)
		b.symbols[o] = name
	}
	return name
}

func (b *builder) nameOf(o types.Object) string {
	if o == nil || o.Pkg() == nil || o.Name() == "_" || !b.Own(o.Pkg()) {
		return ""
	}
	path := o.Pkg().Path()
	switch o := o.(type) {
	case *types.Func:
		o = o.Origin()
		if recv := o.Signature().Recv(); recv != nil {
			named := namedOf(recv.Type())
			if named == nil || !packageLevel(named.Obj()) {
				return "" // a method of an interface literal
			}
			return path + "." + named.Obj().Name() + "." + o.Name()
		}
	case *types.Var:
		if o.IsField() {
			return b.fieldsOf(o.Pkg())[o.Origin()]
		}
	}
	if !packageLevel(o) || o.Name() == "init" {
		return ""
	}
	return path + "." + o.Name()
}

func packageLevel(o types.Object) bool { return o.Pkg() != nil && o.Parent() == o.Pkg().Scope() }

// namedOf gives the declared type behind T, *T and aliases of them.
func namedOf(t types.Type) *types.Named {
	t = types.Unalias(t)
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	named, ok := t.(*types.Named)
	if !ok {
		return nil
	}
	return named.Origin()
}

// underlying gives the type behind the name of an expression. What comes from C has none, and a value from
// there gets the invalid type.
func (b *builder) underlying(e ast.Expr) types.Type {
	if t := b.Info.TypeOf(e); t != nil {
		return t.Underlying()
	}
	return types.Typ[types.Invalid]
}

// fieldsOf names the fields of the types a package declares. A field does not know its type,
// so the types are searched once.
func (b *builder) fieldsOf(pkg *types.Package) map[*types.Var]string {
	if known, ok := b.fields[pkg]; ok {
		return known
	}
	if known, ok := b.Fields.Load(pkg); ok {
		b.fields[pkg] = known.(map[*types.Var]string)
		return b.fields[pkg]
	}
	names := map[*types.Var]string{}
	var walk func(prefix string, t types.Type)
	walk = func(prefix string, t types.Type) {
		switch t := t.(type) {
		case *types.Struct:
			for f := range t.Fields() {
				if _, seen := names[f]; !seen && f.Name() != "_" {
					names[f] = prefix + "." + f.Name()
					walk(names[f], f.Type())
				}
			}
		case container:
			walk(prefix, t.Elem())
		}
	}
	scope := pkg.Scope()
	for _, name := range scope.Names() {
		switch o := scope.Lookup(name).(type) {
		case *types.TypeName:
			if named, ok := o.Type().(*types.Named); ok && named.Obj() == o {
				walk(pkg.Path()+"."+name, named.Underlying())
			}
		case *types.Var:
			walk(pkg.Path()+"."+name, o.Type())
		}
	}
	b.fields[pkg] = names
	if pkg != b.Types { // nobody else sees the types of this check
		b.Fields.Store(pkg, names)
	}
	return names
}

// span is the place from start to end, which must be in one of the emitted files.
func (b *builder) span(start, end token.Pos) facts.Pos {
	s := b.files[b.Fset.File(start)]
	l1, c1 := s.place(start)
	l2, c2 := s.place(end)
	return facts.Pos{File: s.index, Line: l1, Column: c1, EndLine: l2, EndColumn: c2}
}

// place gives line and column in characters. It ignores //line comments.
func (s *source) place(p token.Pos) (line, column int32) {
	offset := s.tok.Offset(p)
	n := s.tok.PositionFor(p, false).Line
	start := s.tok.Offset(s.tok.LineStart(n))
	return int32(n), int32(utf8.RuneCount(s.text[start:min(offset, len(s.text))])) + 1
}

func (s *source) line(p token.Pos) int { return s.tok.PositionFor(p, false).Line }

// code is source text on one line.
func (s *source) code(start, end token.Pos) string {
	text := s.text[s.tok.Offset(start):s.tok.Offset(end)]
	return strings.Join(strings.Fields(string(text)), " ")
}

// addressed finds comments for gokage, and those that miss the exact form of a directive.
var addressed = regexp.MustCompile(`(?i)^//\s*gokage\s*[:-]`)

func (b *builder) comments(s *source) []facts.Comment {
	docs := map[*ast.CommentGroup]ast.Node{}
	doc := func(g *ast.CommentGroup, n ast.Node) {
		if g != nil {
			docs[g] = n
		}
	}
	ast.Inspect(s.ast, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			doc(n.Doc, n)
		case *ast.GenDecl:
			doc(n.Doc, n)
		case *ast.TypeSpec:
			doc(n.Doc, n)
		case *ast.ValueSpec:
			doc(n.Doc, n)
		case *ast.Field:
			doc(n.Doc, n)
		}
		return true
	})
	var out []facts.Comment
	for _, group := range s.ast.Comments {
		for _, c := range group.List {
			if !addressed.MatchString(c.Text) {
				continue
			}
			line, column := s.place(c.Pos())
			start := s.tok.Offset(s.tok.LineStart(int(line)))
			fc := facts.Comment{Line: int(line), Column: int(column), Text: strings.TrimSpace(c.Text),
				Alone: len(bytes.TrimSpace(s.text[start:s.tok.Offset(c.Pos())])) == 0}
			switch n := docs[group]; {
			case n != nil:
				fc.From, fc.To = s.line(n.Pos()), s.line(n.End())
			case fc.Alone:
				fc.From = s.nextCode(int(line))
				fc.To = fc.From
			}
			out = append(out, fc)
		}
	}
	return out
}

// nextCode is the first line after a comment that holds more than a comment.
func (s *source) nextCode(line int) int {
	for line++; line <= s.tok.LineCount(); line++ {
		start := s.tok.Offset(s.tok.LineStart(line))
		text, _, _ := bytes.Cut(s.text[start:], []byte("\n"))
		text = bytes.TrimSpace(text)
		if len(text) > 0 && !bytes.HasPrefix(text, []byte("//")) {
			return line
		}
	}
	return line
}

var identifiers = regexp.MustCompile(`[A-Za-z_]\w*`)

// assignments finds `key = %q`, `key: true` and `"key": 1` in the raw text of a string literal, where
// line breaks and quotes may be escaped.
var assignments = regexp.MustCompile(`(?m)(?:^|["` + "`" + `{,\s]|\\[nt])([A-Za-z][\w-]*)\\?"?(?:\s*=|:)\s*(?:%|\\?["'\[{\d]|true\b|false\b|\\n)`)

// names collects users of our code that references cannot show.
func (b *builder) names(sources []*source) {
	found, linked, assigned, picked := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, s := range sources {
		if !s.test {
			b.pickedKeys(s, picked)
		}
		ast.Inspect(s.ast, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			if !s.test {
				for _, m := range assignments.FindAllStringSubmatch(lit.Value, -1) {
					assigned[m[1]] = true
				}
			}
			if strings.Contains(lit.Value, "{{") {
				for _, name := range identifiers.FindAllString(lit.Value, -1) {
					found[name] = true
				}
			}
			return true
		})
		for _, g := range s.ast.Comments {
			for _, c := range g.List {
				if rest, ok := strings.CutPrefix(c.Text, "//go:linkname "); ok {
					words := strings.Fields(rest)
					target := words[len(words)-1]
					found[target[strings.LastIndex(target, ".")+1:]] = true
					linked[strings.NewReplacer("(*", "", "(", "", ")", "").Replace(target)] = true
				}
			}
		}
	}
	b.out.Names = slices.Sorted(maps.Keys(found))
	b.out.Linked = slices.Sorted(maps.Keys(linked))
	b.out.Assigned = slices.Sorted(maps.Keys(assigned))
	b.out.Picked = slices.Sorted(maps.Keys(picked))
}

// pickedKeys collects what the production code of a file takes out of decoded data by its key.
func (b *builder) pickedKeys(s *source, picked map[string]bool) {
	local := map[*types.Var]string{} // fields of structs inside functions, with their tags
	set := map[ast.Expr]bool{}
	for _, d := range s.ast.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.StructType:
				if t, ok := b.Info.TypeOf(n).(*types.Struct); ok {
					for i := range t.NumFields() {
						local[t.Field(i)] = t.Tag(i)
					}
				}
			case *ast.AssignStmt:
				for _, to := range n.Lhs {
					set[to] = true
				}
			case *ast.IndexExpr:
				if key := b.Info.Types[n.Index].Value; !set[n] && key != nil && key.Kind() == constant.String && holdsAnything(b.Info.TypeOf(n.X)) {
					picked[constant.StringVal(key)] = true
				}
			case *ast.SelectorExpr:
				if v, ok := b.Info.Uses[n.Sel].(*types.Var); ok && !set[n] && local[v] != "" {
					for _, m := range tagNames.FindAllStringSubmatch(local[v], -1) {
						picked[m[1]+":"+m[2]] = true
					}
				}
			}
			return true
		})
	}
}

// tagNames finds the names in `json:"name,omitempty" yaml:"name"`.
var tagNames = regexp.MustCompile(`(\w+):"([^",]+)`)

// holdsAnything tells whether a type is a map from text to values of any type.
func holdsAnything(t types.Type) bool {
	if t == nil {
		return false
	}
	m, ok := t.Underlying().(*types.Map)
	return ok && isString(m.Key()) && types.IsInterface(m.Elem())
}
