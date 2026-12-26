package extract

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"hash"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"

	"github.com/PfauLabs/gokage/internal/facts"
)

// bodies writes down the normalized code of the functions of a production file.
func (b *builder) bodies(s *source) {
	for _, d := range s.ast.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		o := b.Info.Defs[fn.Name]
		symbol := b.symbol(o)
		if symbol == "" {
			continue
		}
		n := normalizer{b: b, h: sha256.New(), locals: map[types.Object]int{}}
		// Parameters are numbered in order, used or not, so that f(a, b) and f(b, a) differ.
		if fn.Recv != nil {
			ast.Inspect(fn.Recv.List[0].Type, func(x ast.Node) bool {
				if id, ok := x.(*ast.Ident); ok && b.Info.Defs[id] != nil {
					n.local(b.Info.Defs[id]) // the T of `func (s *Stack[T])`
				}
				return true
			})
			n.declare(fn.Recv)
		}
		if fn.Type.TypeParams != nil {
			n.declare(fn.Type.TypeParams)
		}
		n.declare(fn.Type.Params)
		if fn.Type.Results != nil {
			n.declare(fn.Type.Results)
		}
		n.write(fn.Body)
		n.body.Func = b.key(symbol)
		n.body.OneLine = oneLine(fn.Body) && (s.line(fn.Body.End())-s.line(fn.Body.Pos()) < longStatement || !hasFunction(fn.Body))
		n.body.NilResults = b.nilResults(fn.Body)
		n.body.Safe = b.safeArgs(fn)
		n.body.Twin = fn.Doc != nil && twin.MatchString(fn.Doc.Text())
		if s.line(fn.Body.End())-s.line(fn.Body.Pos()) <= shortBody {
			n.body.Doc = fn.Doc.Text()
		}
		n.body.Hash = hex.EncodeToString(n.h.Sum(nil)[:16])
		if n.body.Size >= minCode {
			b.code(s, fn, &n.body)
		}
		if n.body.Size <= maxText && n.body.Logic > 0 {
			n.body.Text = b.text(s, fn)
		}
		b.keyLists(s, fn, n.body.Func)
		b.out.Bodies = append(b.out.Bodies, n.body)
	}
}

// shortBody is how many lines a function can have for its doc comment to be of use to a rule.
const shortBody = 8

// twin finds remarks such as "keep in sync with" and "a copy of store.key".
var twin = regexp.MustCompile(`(?i)\b(copied|duplicated|cloned)\s+(from|here|to avoid|because|so)\b|\bin sync with\b|\bkeep\b[^.]{0,40}\b(identical|in sync)\b` +
	`|\b(copy|duplicate|duplicates|mirrors|same as|identical to)\s+(of\s+)?(the\s+)?[\x60\[]?\w+\.\w+`)

// nilResults finds what `return nil, err` gives as nil.
func (b *builder) nilResults(body *ast.BlockStmt) []int32 {
	found := map[int32]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			last := len(n.Results) - 1
			if last < 1 || !isError(b.Info.TypeOf(n.Results[last])) {
				return true
			}
			for i, e := range n.Results[:last] {
				if b.Info.Types[e].IsNil() {
					found[int32(i)] = true
				}
			}
		}
		return true
	})
	return slices.Sorted(maps.Keys(found))
}

// safeArgs finds `if p == C { ... return x, nil }` at the start of a function that may fail later.
func (b *builder) safeArgs(fn *ast.FuncDecl) []facts.SafeArg {
	sig := b.Info.Defs[fn.Name].(*types.Func).Signature()
	if !returnsError(sig.Results()) {
		return nil
	}
	var out []facts.SafeArg
	for _, stmt := range fn.Body.List {
		branch, ok := stmt.(*ast.IfStmt)
		if !ok {
			// A call for a lock may stand before the question.
			switch stmt.(type) {
			case *ast.ExprStmt, *ast.DeferStmt:
				continue
			}
			return out
		}
		if branch.Init != nil || branch.Else != nil {
			return out
		}
		returns, safe := 0, false
		ast.Inspect(branch.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ReturnStmt:
				returns++
				last := len(n.Results) - 1
				safe = last >= 0 && b.Info.Types[n.Results[last]].IsNil()
			}
			return true
		})
		last := len(branch.Body.List) - 1
		if last < 0 {
			return out
		}
		if _, ends := branch.Body.List[last].(*ast.ReturnStmt); !ends || returns != 1 || !safe {
			return out
		}
		cond, ok := ast.Unparen(branch.Cond).(*ast.BinaryExpr)
		if !ok || cond.Op != token.EQL {
			continue
		}
		for _, side := range [][2]ast.Expr{{cond.X, cond.Y}, {cond.Y, cond.X}} {
			value := b.Info.Types[side[1]].Value
			for i := range sig.Params().Len() {
				if value != nil && b.isVar(side[0], sig.Params().At(i)) {
					out = append(out, facts.SafeArg{Param: int32(i), Value: value.ExactString()})
				}
			}
		}
	}
	return out
}

// longStatement is the number of lines from which a single statement with a function in it is no
// longer a line that people write twice rather than import.
const longStatement = 6

func hasFunction(n ast.Node) bool {
	return contains(n, func(n ast.Node) bool {
		_, ok := n.(*ast.FuncLit)
		return ok
	})
}

func oneLine(body *ast.BlockStmt) bool {
	if len(body.List) != 1 {
		return false
	}
	switch body.List[0].(type) {
	case *ast.ReturnStmt, *ast.ExprStmt:
		return true
	}
	return false
}

// normalizer hashes a syntax tree with locals replaced by numbers and all other names by what
// they resolve to.
type normalizer struct {
	b      *builder
	h      hash.Hash
	locals map[types.Object]int
	body   facts.Body
}

func (n *normalizer) declare(fields *ast.FieldList) {
	for _, f := range fields.List {
		for _, name := range f.Names {
			n.local(n.b.Info.Defs[name])
		}
	}
}

func (n *normalizer) local(o types.Object) int {
	i, ok := n.locals[o]
	if !ok {
		i = len(n.locals)
		n.locals[o] = i
	}
	return i
}

func (n *normalizer) write(root ast.Node) {
	ast.Inspect(root, func(x ast.Node) bool {
		if x == nil {
			n.h.Write([]byte{')'})
			return true
		}
		if _, ok := x.(*ast.ParenExpr); ok {
			n.h.Write([]byte{'('}) // its close follows; the kind of the node says enough
			return true
		}
		fmt.Fprintf(n.h, "(%s ", reflect.TypeOf(x).Elem().Name())
		n.count(x)
		n.detail(x)
		return true
	})
}

func (n *normalizer) count(x ast.Node) {
	size, logic := weight(x)
	n.body.Size += size
	n.body.Logic += logic
	switch x.(type) {
	case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
		n.body.Branches++
	}
}

// weight counts a node: expressions and statements, and those that call, compute or branch.
func weight(x ast.Node) (size, logic int) {
	switch x := x.(type) {
	case *ast.CallExpr, *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt,
		*ast.GoStmt, *ast.DeferStmt, *ast.BinaryExpr, *ast.SendStmt, *ast.IncDecStmt:
		return 1, 1
	case *ast.BlockStmt, *ast.ExprStmt, *ast.FieldList, *ast.Field, *ast.ParenExpr, *ast.DeclStmt, *ast.GenDecl:
		return 0, 0
	default:
		if _, ok := x.(ast.Expr); ok {
			return 1, 0
		}
		if _, ok := x.(ast.Stmt); ok {
			return 1, 0
		}
		return 0, 0
	}
}

// detail adds what the kind of a node does not say.
func (n *normalizer) detail(x ast.Node) {
	switch x := x.(type) {
	case *ast.Ident:
		n.ident(x)
	case *ast.BasicLit:
		fmt.Fprintf(n.h, "%q", x.Value)
	default:
		n.h.Write([]byte(operator(x)))
	}
}

// operator is what the kind of a node does not say, except for names and literals.
func operator(x ast.Node) string {
	switch x := x.(type) {
	case *ast.BinaryExpr:
		return x.Op.String()
	case *ast.UnaryExpr:
		return x.Op.String()
	case *ast.AssignStmt:
		return x.Tok.String()
	case *ast.IncDecStmt:
		return x.Tok.String()
	case *ast.BranchStmt:
		return x.Tok.String()
	case *ast.RangeStmt:
		return fmt.Sprintf("%s %t %t", x.Tok, x.Key != nil, x.Value != nil)
	case *ast.ForStmt:
		return fmt.Sprintf("%t %t %t", x.Init != nil, x.Cond != nil, x.Post != nil)
	case *ast.IfStmt:
		return fmt.Sprintf("%t %t", x.Init != nil, x.Else != nil)
	case *ast.SliceExpr:
		return fmt.Sprintf("%t %t %t", x.Low != nil, x.High != nil, x.Max != nil)
	case *ast.CallExpr:
		return strconv.FormatBool(x.Ellipsis != token.NoPos)
	case *ast.ChanType:
		return strconv.Itoa(int(x.Dir))
	}
	return ""
}

func (n *normalizer) ident(id *ast.Ident) {
	o := n.b.Info.ObjectOf(id)
	switch {
	case o == nil:
		if _, ok := n.b.Info.Defs[id]; !ok {
			n.h.Write([]byte(id.Name)) // C.x
		} // else the variable of a type switch, which has an object in each case
	case o.Pkg() == nil:
		n.h.Write([]byte("universe." + o.Name()))
	case packageLevel(o):
		n.h.Write([]byte(o.Pkg().Path() + "." + o.Name()))
	default:
		n.member(o)
	}
}

// member writes a method, a field or a local.
func (n *normalizer) member(o types.Object) {
	switch o := o.(type) {
	case *types.Func:
		n.h.Write([]byte(o.Origin().FullName()))
	case *types.PkgName:
		n.h.Write([]byte(o.Imported().Path()))
	case *types.Var:
		if o.IsField() {
			if symbol := n.b.symbol(o); symbol != "" {
				n.h.Write([]byte(symbol))
			} else {
				fmt.Fprintf(n.h, "%s.%s", o.Pkg().Path(), o.Name())
			}
			return
		}
		fmt.Fprintf(n.h, "$%d", n.local(o))
	default:
		fmt.Fprintf(n.h, "$%d", n.local(o))
	}
}
