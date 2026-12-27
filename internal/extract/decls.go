package extract

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// decls writes down what a file declares at package level.
func (b *builder) decls(s *source) {
	bound := boundNames(s.ast)
	for _, d := range s.ast.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			b.funcDecl(s, d, bound)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					b.typeDecl(s, d, spec)
				case *ast.ValueSpec:
					b.valueDecl(s, d, spec, bound)
				}
			}
		}
	}
}

// boundNames lists functions and variables that are known by name outside Go.
func boundNames(f *ast.File) map[string]bool {
	names := map[string]bool{}
	for _, g := range f.Comments {
		for _, c := range g.List {
			for _, prefix := range []string{"//go:linkname ", "//export "} {
				if rest, ok := strings.CutPrefix(c.Text, prefix); ok {
					if words := strings.Fields(rest); len(words) > 0 {
						names[words[0]] = true
					}
				}
			}
		}
	}
	return names
}

func (b *builder) funcDecl(s *source, d *ast.FuncDecl, bound map[string]bool) {
	fn, ok := b.Info.Defs[d.Name].(*types.Func)
	symbol := b.symbol(fn)
	if !ok || symbol == "" {
		return
	}
	kind, parent := facts.Func, facts.None
	if recv := fn.Signature().Recv(); recv != nil {
		kind = facts.Method
		parent = b.key(b.symbol(namedOf(recv.Type()).Obj()))
	}
	start, end := s.cut(d.Doc, d, nil)
	isKept, unused := kept(d.Doc)
	b.out.Decls = append(b.out.Decls, facts.Decl{
		Key: b.key(symbol), Kind: kind, Name: d.Name.Name, Parent: parent, Same: facts.None,
		Pos: b.span(d.Name.Pos(), d.Name.End()), FromLine: s.line(d.Pos()), ToLine: s.line(d.End()),
		CutStart: start, CutEnd: end, Type: canon(fn.Signature()),
		Bound: d.Body == nil || bound[d.Name.Name], TakesTest: takesTest(fn.Signature()), Kept: isKept, Unused: unused,
		Exposes: b.exposes(fn.Signature()),
		Params:  params(fn.Signature()),
	})
}

// servesTests finds remarks such as "Used only by tests" and those for unparam, and knownUnused "Unused for now" and "It
// serves only as documentation".
var (
	servesTests = regexp.MustCompile(`(?im)\b(use|used|only|needed|exported|exposed|meant|intended|useful|helper|hook|seam)\b[^.]{0,30}` +
		`\b(for|in|by)\s+((the|our|unit|integration)[\s-]+)*(tests?|testing)\b` +
		`|\bfor\s+(unit[\s-]+)?(tests?|testing)(\s+purposes)?\s+only\b|\ballows\s+(unit[\s-]+)?testing\b|\b(lets|allows|enables)\s+((the|our|unit|package)\s+)*tests?\b|\btests?\b[^.]{0,20}\bmatch(es)?\b[^.]{0,3}\b(on|against)\b|nolint:\S*unparam`)
	knownUnused = regexp.MustCompile(`(?im)(^|\.\s)\s*(\w+\s+)?(is\s+)?(currently\s+)?(unused|not\s+used)\s+(for\s+now|yet|at\s+the\s+moment|currently)\b` +
		`|\bserves?\s+(only\s+|solely\s+)?as\s+documentation\b|\bonly\s+(as|for)\s+documentation\b|\bfor\s+documentation\s+(only|purposes)\b` +
		`|(\bnot|n't)\s+seem\s+to\s+be\s+used\b|\bcurrently\s+unused\b|\b(unused|dead\s+code)\W+(retained|kept)\b|\bonly\s[^.]{0,20}\bduring\s+development\b|\bremoved?\s+before\s+committing\b` +
		`|\btodo\b(\([^)]*\))?[:\s]\s*(((use|call|connect)\s+(this|it)\b)|use\.?$|wire\b)` +
		`|\breserved\s+for\s+(future|later)\b|nolint:\S*unused|lint:ignore \S*U1000`)
)

// isDeprecated wants "Deprecated: use X" or "is deprecated". "Replaces the deprecated Y" is said
// of the new field.
var isDeprecated = regexp.MustCompile(`(?im)^\s*deprecated\b|\b(is|are|being|been|now)\s+deprecated\b`)

// deprecated finds fields that are accepted for old configurations and have no effect.
func deprecated(comments ...*ast.CommentGroup) bool {
	return slices.ContainsFunc(comments, func(g *ast.CommentGroup) bool { return isDeprecated.MatchString(g.Text()) })
}

// isPartial finds "Other fields are tolerated but not enforced" and "mirrors the format of Docker
// Compose", and "for parsing old-style metadata".
var isPartial = regexp.MustCompile(`(?i)\b(fields?|keys?|settings?|properties|rest|others?)\b[^.]{0,60}\b(tolerated|ignored|not\s+(enforced|used|read|needed|checked|validated)|unused)\b` +
	`|\bfor\s+completeness\b|\b(old|legacy|previous)[\s-]+(style|format|version|schema|layout)\b|\b(mirrors?|subset\s+of|matches|follows)\b[^.]{0,40}\b(format|schema|spec|specification|layout|config|configuration|file)\b`)

// isPlanned finds "a future socket-based source" and "a network time source will implement it".
var isPlanned = regexp.MustCompile(`(?i)\b(future|planned|upcoming|later)\s+(\w+,?[\s-]+){0,5}(implementations?|implementors?|implementers?|backends?|providers?|sources?|drivers?|adapters?|modules?)\b|\bwill\s+implement\b|\binterface\s+(because|so\s+that)\b|\b(the|is)\s+only\s+(driver|implementation|implementer|backend|provider)\b`)

// keeping are words of which servesTests or knownUnused need one.
var keeping = []string{"test", "used", "unparam", "documentation", "development", "committing", "todo", "dead", "u1000", "reserved"}

// mentions tells whether a text has one of the words in it, in any case. It is a fast way to
// tell that a slow pattern cannot match.
func mentions(text string, words []string) bool {
	text = strings.ToLower(text)
	return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(text, w) })
}

// kept tells whether a comment keeps a declaration that production code does not use, and
// whether it does so although nothing else uses it either.
func kept(comments ...*ast.CommentGroup) (kept, unused bool) {
	for _, g := range comments {
		if g != nil {
			text := wholeText(g)
			if !mentions(text, keeping) {
				continue
			}
			unused = unused || knownUnused.MatchString(text)
			kept = kept || unused || servesTests.MatchString(text)
		}
	}
	return kept, unused
}

// wholeText is a comment with the directives such as //nolint, which Text leaves out.
func wholeText(g *ast.CommentGroup) string {
	var text strings.Builder
	for _, c := range g.List {
		text.WriteString(strings.TrimPrefix(c.Text, "//") + "\n")
	}
	return text.String()
}

func takesTest(sig *types.Signature) bool {
	for v := range sig.Params().Variables() {
		if n := namedOf(v.Type()); n != nil && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "testing" {
			return true
		}
	}
	return false
}

func (b *builder) typeDecl(s *source, d *ast.GenDecl, spec *ast.TypeSpec) {
	symbol := b.symbol(b.Info.Defs[spec.Name])
	if symbol == "" {
		return
	}
	key := b.key(symbol)
	o := b.Info.Defs[spec.Name]
	exposes := b.exposes(o.Type().Underlying())
	if o.(*types.TypeName).IsAlias() {
		exposes = b.exposes(o.Type())
	}
	start, end := s.cut(d.Doc, d, spec)
	isKept, unused := kept(d.Doc, spec.Doc, spec.Comment)
	comment := strings.Join(strings.Fields(d.Doc.Text()+" "+spec.Doc.Text()), " ")
	b.out.Decls = append(b.out.Decls, facts.Decl{
		Key: key, Kind: facts.TypeName, Name: spec.Name.Name, Parent: facts.None, Same: facts.None,
		Pos: b.span(spec.Name.Pos(), spec.Name.End()), FromLine: s.line(spec.Pos()), ToLine: s.line(spec.End()),
		CutStart: start, CutEnd: end, Kept: isKept, Unused: unused, Exposes: exposes,
		Partial: isPartial.MatchString(comment), Planned: isPlanned.MatchString(comment),
		Alias: o.(*types.TypeName).IsAlias(), Generic: spec.TypeParams != nil, Type: canon(o.Type().Underlying()),
	})
	switch t := spec.Type.(type) {
	case *ast.StructType:
		b.fieldDecls(s, key, t)
	case *ast.InterfaceType:
		for _, m := range t.Methods.List {
			for _, name := range m.Names {
				fn, ok := b.Info.Defs[name].(*types.Func)
				if symbol := b.symbol(fn); ok && symbol != "" { // an alias of an interface literal has none
					d := b.member(s, facts.InterfaceMethod, symbol, name.Name, key, name, m, canon(fn.Signature()))
					_, d.Unused = kept(m.Doc, m.Comment)
				}
			}
		}
	}
}

func (b *builder) fieldDecls(s *source, parent facts.Key, t *ast.StructType) {
	for _, f := range t.Fields.List {
		tag := ""
		if f.Tag != nil {
			if text, err := strconv.Unquote(f.Tag.Value); err == nil {
				tag = text
			}
		}
		names := f.Names
		embedded := len(names) == 0
		if embedded {
			names = []*ast.Ident{embeddedName(f.Type)}
		}
		for _, name := range names {
			v, ok := b.Info.Defs[name].(*types.Var)
			if !ok {
				continue
			}
			symbol := b.symbol(v)
			if symbol == "" {
				continue
			}
			d := b.member(s, facts.Field, symbol, name.Name, parent, name, f, canon(v.Type()))
			d.Tag, d.Embedded, d.Exposes, d.Kept = tag, embedded, b.exposes(v.Type()), deprecated(f.Doc, f.Comment)
			_, d.Unused = kept(f.Doc, f.Comment)
			if inner := structIn(f.Type); inner != nil {
				b.fieldDecls(s, d.Key, inner)
			}
		}
	}
}

// structIn finds a struct written in place as the type of a field.
func structIn(t ast.Expr) *ast.StructType {
	for {
		switch x := t.(type) {
		case *ast.StructType:
			return x
		case *ast.StarExpr:
			t = x.X
		case *ast.ArrayType:
			t = x.Elt
		case *ast.MapType:
			t = x.Value
		default:
			return nil
		}
	}
}

func embeddedName(t ast.Expr) *ast.Ident {
	for {
		switch x := t.(type) {
		case *ast.Ident:
			return x
		case *ast.StarExpr:
			t = x.X
		case *ast.SelectorExpr:
			return x.Sel
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		case *ast.ParenExpr:
			t = x.X
		default:
			return nil
		}
	}
}

func (b *builder) member(s *source, kind facts.Kind, symbol, name string, parent facts.Key, id *ast.Ident, whole ast.Node, typ string) *facts.Decl {
	b.out.Decls = append(b.out.Decls, facts.Decl{
		Key: b.key(symbol), Kind: kind, Name: name, Parent: parent, Same: facts.None,
		Pos: b.span(id.Pos(), id.End()), FromLine: s.line(whole.Pos()), ToLine: s.line(whole.End()), Type: typ,
	})
	return &b.out.Decls[len(b.out.Decls)-1]
}

func (b *builder) valueDecl(s *source, d *ast.GenDecl, spec *ast.ValueSpec, bound map[string]bool) {
	kind := facts.Var
	if d.Tok == token.CONST {
		kind = facts.Const
	}
	start, end := 0, 0
	// A constant without a value repeats the one above it, and iota counts lines.
	if len(spec.Names) == 1 && (kind == facts.Var || !implicit(d)) {
		start, end = s.cut(d.Doc, d, spec)
	}
	group := 0
	if len(d.Specs) > 1 {
		group = s.line(d.Pos())
	}
	isKept, unused := kept(d.Doc, spec.Doc, spec.Comment)
	runs := kind == facts.Var && slices.ContainsFunc(spec.Values, b.hasEffect)
	for i, name := range spec.Names {
		o := b.Info.Defs[name]
		symbol := b.symbol(o)
		if symbol == "" {
			continue
		}
		c, isConst := o.(*types.Const)
		same := facts.None
		if isConst && i < len(spec.Values) {
			same = b.key(b.symbol(b.constantIn(spec.Values[i], c.Type())))
		}
		b.out.Decls = append(b.out.Decls, facts.Decl{
			Key: b.key(symbol), Kind: kind, Name: name.Name, Parent: facts.None, Same: same,
			Pos: b.span(name.Pos(), name.End()), FromLine: s.line(spec.Pos()), ToLine: s.line(spec.End()),
			CutStart: start, CutEnd: end, Group: group, Runs: runs, Type: canon(o.Type()), Bound: bound[name.Name], Kept: isKept, Unused: unused, Exposes: b.exposes(o.Type()),
			Zero: isConst && isZero(c.Val()),
		})
	}
}

// constantIn is the constant of type t that an expression consists of, nil for anything else.
func (b *builder) constantIn(e ast.Expr, t types.Type) types.Object {
	var id *ast.Ident
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	default:
		return nil
	}
	if c, ok := b.Info.Uses[id].(*types.Const); ok && types.Identical(c.Type(), t) {
		return c
	}
	return nil
}

// implicit tells whether constants of the group depend on their place in it.
func implicit(d *ast.GenDecl) bool {
	found := false
	for _, spec := range d.Specs {
		v, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		found = found || len(v.Values) == 0 || contains(v, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			return ok && id.Name == "iota"
		})
	}
	return found
}

// cut finds the bytes to delete to remove a declaration with its comments and line breaks.
// spec is one of several in a group, or nil.
func (s *source) cut(doc *ast.CommentGroup, whole ast.Decl, spec ast.Spec) (start, end int) {
	from, to := whole.Pos(), whole.End()
	if group, ok := whole.(*ast.GenDecl); ok && len(group.Specs) > 1 {
		from, to = spec.Pos(), spec.End()
		doc, _ = specComments(spec)
	}
	if doc != nil {
		from = doc.Pos()
	}
	if _, trailing := specComments(spec); trailing != nil {
		to = max(to, trailing.End())
	}
	start, end = s.tok.Offset(from), s.tok.Offset(to)
	for start > 0 && (s.text[start-1] == ' ' || s.text[start-1] == '\t') {
		start--
	}
	for end < len(s.text) && s.text[end] != '\n' {
		if c := s.text[end]; c != ' ' && c != '\t' && c != '\r' {
			return s.tok.Offset(from), end // something else stands on the line
		}
		end++
	}
	end = min(end+1, len(s.text))
	if isBlank(s.text, end) && (start == 0 || isBlankBefore(s.text, start)) {
		end += bytes.IndexByte(s.text[end:], '\n') + 1
	}
	return start, end
}

func specComments(spec ast.Spec) (doc, trailing *ast.CommentGroup) {
	switch spec := spec.(type) {
	case *ast.TypeSpec:
		return spec.Doc, spec.Comment
	case *ast.ValueSpec:
		return spec.Doc, spec.Comment
	}
	return nil, nil
}

// isBlank tells whether nothing but space stands between a place and the end of its line.
func isBlank(text []byte, at int) bool {
	line, _, ended := bytes.Cut(text[at:], []byte("\n"))
	return ended && len(bytes.TrimSpace(line)) == 0
}

// isBlankBefore tells whether the line above the one that starts at a place is empty.
func isBlankBefore(text []byte, at int) bool {
	above := text[:at-1] // without the line break that ends it
	return len(bytes.TrimSpace(above[bytes.LastIndexByte(above, '\n')+1:])) == 0
}
