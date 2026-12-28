package extract

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

var (
	// linked finds `[Client.Dial]`, qualified names such as auth.Token and Client.dial.
	linked    = regexp.MustCompile(`(^|[\s("])\[\*?([A-Za-z_]\w*(?:\.[A-Za-z_]\w*){0,2})\]($|[\s.,;)'"])`)
	qualified = regexp.MustCompile("(^|[\\s(`\"])\\*?([A-Za-z_]\\w*)\\.([A-Za-z_]\\w*)")
	// subject finds the name at the beginning of a comment: "parseHeader reads".
	subject = regexp.MustCompile(`^([A-Za-z_]\w*) (is|are|has|holds|[a-z]+[^s\W]s)\b`)
	// heading finds the title of a group: "ForRange fields".
	heading = regexp.MustCompile(`^\w+ (fields|options|methods|names|constants|values|types|settings|flags|states|errors)\b`)
	// twoWords finds a name that no sentence has: RoundTrip and roundTrip.
	twoWords = regexp.MustCompile(`[a-z0-9][A-Z]`)
	// isCode finds comments with code in them, mostly some that was switched off.
	isCode = regexp.MustCompile(`:=|[{};]\s*$|^\s*\}|\bfunc\b.*\(|^\s*(return|if|for|var|case|import)\b.*[(){}]|\w\(.*,.*\)|^\s*[\w.]+\(.*\)\s*$|[\w)\]] = \S|@\w+`)
	// elsewhere finds remarks about another time or another program.
	elsewhere = regexp.MustCompile(`(?i)\b(previous(ly)?|formerly|former|used to|no longer|any ?more|gone|replac\w+|remov\w+|renam\w+|delet\w+|legacy|obsolete|deprecated|retired|histor\w+|once was|todo|fixme|planned|future|will|would|could|should|if we|instead of|upstream|kubernetes|k8s|java|python|rust|typescript|javascript|c\+\+|port(ed)? (of|from)|similar to|equivalent|analog\w*|e\.g\.|hypothetical|imagine\w*|example|pseudo\w*)\b|旧|移除|删除|并入|迁移|替代|раньше|удал[её]н|бывш|замен`)
)

// references notes names in the comments of production code that neither the package nor what it imports
// has. The rule looks for them in the rest of the project.
func (b *builder) references(s *source) {
	documents := documented(s.ast)
	for _, g := range s.ast.Comments {
		if g.End() < s.ast.Package && s.ast.Doc != g {
			continue // a license
		}
		if !slices.ContainsFunc(g.List, func(c *ast.Comment) bool { return mayRefer(c.Text) }) {
			continue
		}
		var lines []string
		code := false
		for _, c := range g.List {
			if !strings.HasPrefix(c.Text, "// ") {
				lines = append(lines, "")
				code = code || len(c.Text) > 2 && !strings.HasPrefix(c.Text, "//\t") && !strings.HasPrefix(c.Text, "//go:")
				continue
			}
			line := c.Text[3:]
			if strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t") {
				line = "" // an example
			}
			code = code || isCode.MatchString(line)
			lines = append(lines, line)
		}
		if code {
			continue
		}
		if m := subject.FindStringSubmatchIndex(lines[0]); m != nil && !elsewhere.MatchString(lines[0]) && !heading.MatchString(lines[0]) {
			if first, own := lines[0][m[2]:m[3]], documents[g]; own != "" && twoWords.MatchString(first) && !strings.HasPrefix(strings.ToLower(own), strings.ToLower(first)) {
				start := g.Pos() + token.Pos(3+m[2])
				b.out.References = append(b.out.References, facts.Reference{Text: first, Name: first, Documents: own, Pos: b.span(start, start+token.Pos(len(first)))})
			}
		}
		for i, c := range g.List {
			around := strings.Join(lines[max(0, i-1):min(len(lines), i+2)], " ")
			if lines[i] == "" || !mayRefer(c.Text) || elsewhere.MatchString(around) {
				continue
			}
			for _, m := range linked.FindAllStringSubmatchIndex(lines[i], -1) {
				if slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "["+lines[i][m[4]:m[5]]+"]:") }) {
					continue // it leads to a URL
				}
				b.reference(s, c, lines[i], m[4], m[5], true)
			}
			for _, m := range qualified.FindAllStringSubmatchIndex(lines[i], -1) {
				if rest := lines[i][m[7]:]; !strings.HasPrefix(rest, "*") && !strings.HasPrefix(rest, "/") && !strings.HasPrefix(rest, "-") {
					b.reference(s, c, lines[i], m[4], m[7], false)
				}
			}
		}
	}
}

// mayRefer spares most comments the regular expressions. It looks for a bracket, a point inside of a word
// and a capital inside of the first one.
func mayRefer(comment string) bool {
	first := true
	for i := 3; i < len(comment); i++ {
		switch c, before := comment[i], comment[i-1]; {
		case c == '[' || before == '.' && isLetter(c) && i > 3 && isLetter(comment[i-2]):
			return true
		case c == ' ' && i > 3:
			first = false
		case first && 'A' <= c && c <= 'Z' && i > 3 && before != ' ':
			return true
		}
	}
	return false
}

func isLetter(c byte) bool { return 'a' <= c|0x20 && c|0x20 <= 'z' || '0' <= c && c <= '9' || c == '_' }

// documented gives the names of the declarations that comments stand above. Other linters look at functions,
// types and values that are exported. A comment above a group may speak of all that begins like it.
func documented(f *ast.File) map[*ast.CommentGroup]string {
	out := map[*ast.CommentGroup]string{}
	add := func(doc *ast.CommentGroup, names ...*ast.Ident) {
		if doc != nil && len(names) == 1 && !names[0].IsExported() {
			out[doc] = names[0].Name
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			add(n.Doc, n.Name)
			return false
		case *ast.GenDecl:
			if len(n.Specs) == 1 && !n.Lparen.IsValid() {
				switch spec := n.Specs[0].(type) {
				case *ast.TypeSpec:
					add(n.Doc, spec.Name)
				case *ast.ValueSpec:
					add(n.Doc, spec.Names...)
				}
			}
		case *ast.TypeSpec:
			add(n.Doc, n.Name)
		case *ast.ValueSpec:
			add(n.Doc, n.Names...)
		case *ast.Field:
			if n.Doc != nil && len(n.Names) == 1 {
				out[n.Doc] = n.Names[0].Name
			}
		}
		return true
	})
	return out
}

// reference looks a name up as the documentation of Go does, and notes it if it leads nowhere.
func (b *builder) reference(s *source, c *ast.Comment, line string, from, to int, isLink bool) {
	parts := strings.Split(line[from:to], ".")
	r := facts.Reference{Text: line[from:to], Name: parts[0]}
	switch o := b.Types.Scope().Lookup(parts[0]); {
	case strings.HasSuffix(line[from:to], "XXX"):
		return // stands for several
	case o == nil && len(parts) == 1:
		if !twoWords.MatchString(parts[0]) || !token.IsExported(parts[0]) {
			return
		}
	case o == nil: // a package
		if !token.IsExported(parts[1]) || parts[0] != strings.ToLower(parts[0]) || len(parts[0]) < 3 || b.isValue(s, parts[0]) {
			return
		}
		r.Package, r.Name = parts[0], parts[1]
		for _, pkg := range b.known(parts[0]) {
			if pkg.Scope().Lookup(parts[1]) != nil || !b.Own(pkg) && !(isLink && pkg.Complete()) {
				return
			}
		}
	case len(parts) == 1:
		return
	default: // a type with a field or a method
		t, ok := o.(*types.TypeName)
		if !ok || !twoWords.MatchString(parts[1]) && !isLink {
			return
		}
		if m, _, _ := types.LookupFieldOrMethod(t.Type(), true, b.Types, parts[1]); m != nil {
			return
		}
		r.Owner, r.Name = parts[0], parts[1]
	}
	start := c.Pos() + token.Pos(3+from)
	r.Pos = b.span(start, start+token.Pos(to-from))
	b.out.References = append(b.out.References, r)
}

// known lists the packages with a name that this one can see, also through others.
func (b *builder) known(name string) []*types.Package {
	if b.byName == nil {
		b.byName = map[string][]*types.Package{}
		seen := map[*types.Package]bool{}
		var visit func(*types.Package)
		visit = func(p *types.Package) {
			if seen[p] {
				return
			}
			seen[p] = true
			b.byName[p.Name()] = append(b.byName[p.Name()], p)
			for _, q := range p.Imports() {
				visit(q)
			}
		}
		visit(b.Types)
	}
	return b.byName[name]
}

// isValue tells whether the file has a variable with this name, or an import under it.
func (b *builder) isValue(s *source, name string) bool {
	if s.values == nil {
		s.values = map[string]bool{}
		for id, o := range b.Info.Defs {
			if _, isVar := o.(*types.Var); isVar && s.ast.FileStart <= id.Pos() && id.Pos() < s.ast.FileEnd {
				s.values[id.Name] = true
			}
		}
		for _, spec := range s.ast.Imports {
			if spec.Name != nil {
				s.values[spec.Name.Name] = true
			}
		}
	}
	return s.values[name]
}
