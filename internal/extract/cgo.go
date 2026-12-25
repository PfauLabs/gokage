package extract

import (
	"go/ast"
	"go/types"
	"maps"
	"slices"

	"github.com/PfauLabs/gokage/internal/facts"
)

// withoutC gives the files and the type information for the SSA builder. The type checker
// knows nothing of `C.x` and gives it an invalid type, on which the builder panics. Functions
// that touch such a value lose their bodies. The types they work with count as converted to
// interfaces, because nothing shows that they are not.
func (b *builder) withoutC() ([]*ast.File, *types.Info) {
	unknown := map[ast.Expr]bool{}
	for e, tv := range b.Info.Types {
		// `len` of a constant has no signature, though everything about it is known.
		if tv.Type != nil && !tv.IsBuiltin() && isUnknown(tv.Type) {
			unknown[e] = true
		}
	}
	// Info.Types leaves out what it knows nothing about, but not the names in it.
	for id, o := range b.Info.Uses {
		if _, ok := o.(*types.Var); ok && isUnknown(o.Type()) {
			unknown[id] = true
		}
	}
	if len(unknown) == 0 && !slices.ContainsFunc(b.Files, importsC) {
		return b.Files, b.Info
	}
	touches := func(n ast.Node) bool {
		found := false
		ast.Inspect(n, func(n ast.Node) bool {
			if e, ok := n.(ast.Expr); ok && (unknown[e] || b.isC(e)) {
				found = true
			}
			return !found
		})
		return found
	}
	files := make([]*ast.File, len(b.Files))
	for i, f := range b.Files {
		cut := *f
		cut.Decls = slices.Clone(f.Decls)
		for j, d := range cut.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil && touches(fn) {
				b.assumeConverted(f, fn)
				external := *fn
				external.Body = nil
				cut.Decls[j] = &external
			}
		}
		files[i] = &cut
	}
	info := *b.Info
	info.InitOrder = slices.DeleteFunc(slices.Clone(info.InitOrder), func(v *types.Initializer) bool { return touches(v.Rhs) })
	return files, &info
}

// isUnknown finds the invalid type, also inside other types.
func isUnknown(t types.Type) bool {
	switch t := types.Unalias(t).(type) {
	case *types.Basic:
		return t.Kind() == types.Invalid
	case *types.Pointer:
		return isUnknown(t.Elem())
	case *types.Slice:
		return isUnknown(t.Elem())
	case *types.Array:
		return isUnknown(t.Elem())
	case *types.Map:
		return isUnknown(t.Key()) || isUnknown(t.Elem())
	case *types.Chan:
		return isUnknown(t.Elem())
	case *types.Tuple:
		for v := range t.Variables() {
			if isUnknown(v.Type()) {
				return true
			}
		}
	case *types.Signature:
		return isUnknown(t.Params()) || isUnknown(t.Results())
	}
	return false
}

func importsC(f *ast.File) bool {
	return slices.ContainsFunc(f.Imports, func(s *ast.ImportSpec) bool { return s.Path.Value == `"C"` })
}

// isC tells whether an expression is `C.x`.
func (b *builder) isC(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	name, ok := b.Info.Uses[x].(*types.PkgName)
	return ok && name.Imported().Path() == "C"
}

func (b *builder) assumeConverted(f *ast.File, fn *ast.FuncDecl) {
	s := b.files[b.Fset.File(f.FileStart)]
	if s == nil {
		return // only checked along with the others
	}
	found := map[facts.Key]bool{}
	ast.Inspect(fn, func(n ast.Node) bool {
		if e, ok := n.(ast.Expr); ok {
			if t := b.Info.TypeOf(e); t != nil {
				if named := namedOf(t); named != nil {
					if k := b.key(b.symbol(named.Obj())); k != facts.None {
						found[k] = true
					}
				}
			}
		}
		return true
	})
	from := b.key(b.symbol(b.Info.Defs[fn.Name]))
	for _, k := range slices.Sorted(maps.Keys(found)) {
		b.out.Conversions = append(b.out.Conversions, facts.Conversion{From: from, Type: k, Direct: true, Pointer: true,
			Interface: facts.None, Taker: facts.None, File: s.index, Line: int32(s.line(fn.Pos()))})
	}
}
