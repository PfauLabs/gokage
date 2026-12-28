package extract

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// member is a field or a getter of a value, such as r.Width or r.GetWidth().
type member struct {
	of   ast.Expr
	base string // of as written
	name string
	typ  types.Type
	code string
}

func plainName(name string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(name))
}

// slips finds copies of a line in which one name was not changed, as in `if in.Height != nil { out.Height =
// *in.Width }`.
func (b *builder) slips(s *source, fn *ast.FuncDecl, from facts.Key) {
	b.flags(s, from, fn.Body)
	for n := range ast.Preorder(fn.Body) {
		if block, ok := n.(*ast.BlockStmt); ok {
			b.guards(s, from, block.List)
		}
	}
}

// memberOf takes a value apart. What converts it or handles it alone, as in
// strings.TrimSpace(r.Name), leaves it what it is.
func (b *builder) memberOf(s *source, e ast.Expr) (member, bool) {
	switch e := ast.Unparen(e).(type) {
	case *ast.StarExpr:
		return b.memberOf(s, e.X)
	case *ast.UnaryExpr:
		if e.Op == token.AND {
			return b.memberOf(s, e.X)
		}
	case *ast.SelectorExpr:
		if v, ok := b.Info.Uses[e.Sel].(*types.Var); ok && v.IsField() && isPath(e.X) {
			return member{e.X, s.code(e.X.Pos(), e.X.End()), e.Sel.Name, v.Type(), s.code(e.Pos(), e.End())}, true
		}
	case *ast.CallExpr:
		if len(e.Args) == 1 {
			return b.memberOf(s, e.Args[0])
		}
		sel, ok := ast.Unparen(e.Fun).(*ast.SelectorExpr)
		if fn := b.callee(e); ok && len(e.Args) == 0 && fn != nil && fn.Signature().Recv() != nil && fn.Signature().Results().Len() == 1 && isPath(sel.X) {
			return member{sel.X, s.code(sel.X.Pos(), sel.X.End()), strings.TrimPrefix(fn.Name(), "Get"), fn.Signature().Results().At(0).Type(), s.code(e.Pos(), e.End())}, true
		}
	}
	return member{}, false
}

// isPath: a variable, or a field of one.
func isPath(e ast.Expr) bool {
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			return true
		case *ast.SelectorExpr:
			e = x.X
		default:
			return false
		}
	}
}

// flag is a flag that a function binds to a variable, as in fs.StringVar(&o.Host, "host", "", "").
type flag struct {
	name string
	member
	at ast.Node
}

func (x flag) fits() bool { return plainName(x.name) == plainName(x.member.name) }

// flags finds two flags for one variable, while the variable with the name of the second has none.
func (b *builder) flags(s *source, from facts.Key, body *ast.BlockStmt) {
	all := b.boundFlags(s, body)
	for _, x := range all {
		same := func(y flag) bool { return y.base == x.base && y.member.name == x.member.name }
		right := slices.IndexFunc(all, func(y flag) bool { return same(y) && y.fits() })
		used := slices.ContainsFunc(all, func(y flag) bool { return y.base == x.base && plainName(y.member.name) == plainName(x.name) })
		if right < 0 || used || x.fits() || related(x.name, x.member.name) {
			continue
		}
		if x.base == "" { // a variable of its own
			if name, ok := inScope(b.Info.Uses[x.of.(*ast.Ident)], x.name); ok {
				b.slip(s, from, facts.SlipFlag, x.at, all[right].at, x.name, x.code, name)
			}
		} else if name, ok := b.sibling(x.member, x.name); ok {
			b.slip(s, from, facts.SlipFlag, x.at, all[right].at, x.name, x.code, x.base+"."+name)
		}
	}
}

func (b *builder) boundFlags(s *source, body *ast.BlockStmt) []flag {
	var out []flag
	for n := range ast.Preorder(body) {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) < 3 {
			continue
		}
		fn := b.callee(call)
		if fn == nil || !strings.HasSuffix(strings.TrimSuffix(fn.Name(), "P"), "Var") || b.symbol(fn) != "" {
			continue
		}
		v := b.Info.Types[call.Args[1]].Value
		to, ok := ast.Unparen(call.Args[0]).(*ast.UnaryExpr)
		if !ok || to.Op != token.AND || v == nil || v.Kind() != constant.String || len(constant.StringVal(v)) < 2 {
			continue
		}
		if m, ok := b.memberOf(s, to.X); ok {
			out = append(out, flag{constant.StringVal(v), m, call})
		} else if id, ok := ast.Unparen(to.X).(*ast.Ident); ok {
			out = append(out, flag{constant.StringVal(v), member{id, "", id.Name, b.Info.TypeOf(id), id.Name}, call})
		}
	}
	return out
}

// inScope gives the variable beside v that has the name and the type of v.
func inScope(v types.Object, name string) (string, bool) {
	if v == nil || v.Parent() == nil {
		return "", false
	}
	for _, other := range v.Parent().Names() {
		o, ok := v.Parent().Lookup(other).(*types.Var)
		if ok && plainName(other) == plainName(name) && types.Identical(o.Type(), v.Type()) {
			return other, true
		}
	}
	return "", false
}

// sibling gives the field of the same value that has the name, if it has the type of m.
func (b *builder) sibling(m member, name string) (string, bool) {
	t := b.Info.TypeOf(m.of)
	if t == nil {
		return "", false
	}
	name = plainName(name)
	visible := func(o types.Object) bool { return o.Exported() || o.Pkg() == b.Types }
	elem := t
	if p, ok := t.Underlying().(*types.Pointer); ok {
		elem = p.Elem()
	}
	if s, ok := elem.Underlying().(*types.Struct); ok {
		for f := range s.Fields() {
			if plainName(f.Name()) == name && visible(f) && types.Identical(f.Type(), m.typ) {
				return f.Name(), true
			}
		}
	}
	return "", false
}

func (b *builder) slip(s *source, from facts.Key, kind facts.SlipKind, at, right ast.Node, target, have, want string) {
	pos := b.span(at.Pos(), at.End())
	if slices.ContainsFunc(b.out.Slips, func(x facts.Slip) bool { return x.Pos == pos }) {
		return // a && b && c has a && b in it
	}
	b.out.Slips = append(b.out.Slips, facts.Slip{Kind: kind, From: from, Pos: pos, Right: b.span(right.Pos(), right.End()),
		Target: target, Have: have, Want: want, Explained: s.explained(at, at)})
}

// related: RawBody comes from Body, and one of the two stands for both.
func related(x, y string) bool {
	x, y = plainName(x), plainName(y)
	return strings.Contains(x, y) || strings.Contains(y, x)
}

// guards finds `if in.Height != nil { out.Width = *in.Width }` between others that use what they ask for.
func (b *builder) guards(s *source, from facts.Key, list []ast.Stmt) {
	type guard struct {
		asked member
		uses  map[string]bool
		// parts are what the body takes out of the member, as Name in *in.User.Name.
		parts map[string]bool
		stmt  *ast.IfStmt
	}
	var all []guard
	for _, stmt := range list {
		n, ok := stmt.(*ast.IfStmt)
		if !ok || n.Init != nil || n.Else != nil || len(n.Body.List) != 1 {
			continue
		}
		cond, ok := ast.Unparen(n.Cond).(*ast.BinaryExpr)
		if !ok || cond.Op != token.NEQ && cond.Op != token.GTR || b.Info.Types[cond.Y].Value == nil && !b.Info.Types[cond.Y].IsNil() {
			continue
		}
		asked, ok := b.memberOf(s, cond.X)
		if !ok {
			continue
		}
		g := guard{asked, map[string]bool{}, map[string]bool{}, n}
		if _, ok := n.Body.List[0].(*ast.AssignStmt); !ok {
			continue
		}
		for m := range ast.Preorder(n.Body) {
			if e, ok := m.(ast.Expr); ok {
				if sel, ok := e.(*ast.SelectorExpr); ok {
					if used, ok := b.memberOf(s, sel.X); ok && used.base == asked.base {
						g.parts[sel.Sel.Name] = true
					}
				}
				if used, ok := b.memberOf(s, e); ok && used.base == asked.base {
					g.uses[used.name] = true
				}
			}
		}
		all = append(all, g)
	}
	for _, g := range all {
		if len(g.uses) != 1 || g.uses[g.asked.name] || !b.hasAll(g.asked.typ, g.parts) {
			continue
		}
		for _, h := range all {
			// The one that the body uses has a guard of its own.
			if h.asked.base == g.asked.base && len(h.uses) == 1 && h.uses[h.asked.name] && g.uses[h.asked.name] {
				b.slip(s, from, facts.SlipGuard, g.stmt, h.stmt, g.asked.name, h.asked.code, g.asked.code)
			}
		}
	}
}

// hasAll tells whether a type has fields or methods with these names.
func (b *builder) hasAll(t types.Type, names map[string]bool) bool {
	for name := range names {
		if o, _, _ := types.LookupFieldOrMethod(t, true, b.Types, name); o == nil {
			return false
		}
	}
	return true
}

// tags finds two fields of a struct with one name for a library, as in `yaml:"uriProtocols"` beside two
// fields. go vet does this for json and xml.
func (b *builder) tags(s *source) {
	type tagged struct {
		field *ast.Ident
		tag   *ast.BasicLit
		name  string
	}
	for n := range ast.Preorder(s.ast) {
		t, ok := n.(*ast.StructType)
		if !ok {
			continue
		}
		var order []string
		byKey := map[string][]tagged{}
		for _, f := range t.Fields.List {
			if f.Tag == nil || len(f.Names) != 1 {
				continue
			}
			text, err := strconv.Unquote(f.Tag.Value)
			if err != nil {
				continue
			}
			for _, m := range tagPart.FindAllStringSubmatch(text, -1) {
				if name, _, _ := strings.Cut(m[2], ","); name != "" && name != "-" && slices.Contains(keyTags, m[1]) {
					if byKey[m[1]] == nil {
						order = append(order, m[1])
					}
					byKey[m[1]] = append(byKey[m[1]], tagged{f.Names[0], f.Tag, name})
				}
			}
		}
		for _, key := range order {
			all := byKey[key]
			fits := func(x tagged) bool { return plainName(x.name) == plainName(x.field.Name) }
			named := 0 // whether the tag gives names at all
			for _, x := range all {
				if fits(x) {
					named++
				}
			}
			if 2*named < len(all) {
				continue
			}
			for _, x := range all {
				right := slices.IndexFunc(all, func(y tagged) bool { return y.name == x.name && fits(y) })
				if fits(x) || right < 0 || related(x.field.Name, x.name) {
					continue
				}
				b.slip(s, facts.None, facts.SlipTag, x.tag, all[right].tag, x.field.Name, key+`:"`+x.name+`"`, "")
			}
		}
	}
}

// keyTags give a field the name that it has in data. go vet looks at those for json and xml.
var keyTags = []string{"yaml", "toml", "mapstructure", "koanf", "hcl", "ini", "env", "db", "bson", "dynamodbav", "msgpack", "cbor", "csv", "form", "url", "query", "schema", "header", "path", "uri", "param"}

var tagPart = regexp.MustCompile(`(\w+):"([^"]*)"`)
