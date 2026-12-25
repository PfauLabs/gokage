package extract

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"hash/fnv"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/PfauLabs/gokage/internal/facts"
)

const (
	// minCode is the size from which a body is worth comparing piece by piece.
	minCode = 12
	// longAtom is the length from which a literal is shortened to its start and a hash.
	longAtom = 80
)

// coder takes a body apart: into statements that know their shape, and the names and literals
// in them.
type coder struct {
	b      *builder
	s      *source
	locals map[types.Object]int32
	// switched holds the variables of type switches, which are no objects.
	switched map[*ast.Ident]int32
	body     *facts.Body
	leaves   [][]int32
	shapes   []*shape
	// around holds the loops, switches and function literals that a break, continue or return
	// can end.
	around []scope
}

// scope is a statement that others inside can end.
type scope struct {
	stmt     int
	loop     bool
	function bool
}

// shape collects what a statement looks like without its names and literals.
type shape struct{ text []byte }

func (s *shape) add(text string) { s.text = append(append(s.text, text...), ' ') }

// code fills in the statements of a body.
func (b *builder) code(s *source, fn *ast.FuncDecl, body *facts.Body) {
	c := &coder{b: b, s: s, locals: map[types.Object]int32{}, switched: map[*ast.Ident]int32{}, body: body}
	for _, fields := range []*ast.FieldList{fn.Recv, fn.Type.Params, fn.Type.Results} {
		if fields == nil {
			continue
		}
		for _, f := range fields.List {
			for _, name := range f.Names {
				if o := b.Info.Defs[name]; o != nil {
					c.local(o)
				}
			}
		}
	}
	body.Params = int32(len(body.Locals))
	c.block(fn.Body.List)
	for i, leaves := range c.leaves {
		body.Stmts[i].Leaves = int32(len(leaves))
		body.Leaves = append(body.Leaves, leaves...)
		h := fnv.New64a()
		h.Write(c.shapes[i].text)
		body.Stmts[i].Shape = b.shape(h.Sum64())
	}
}

func (b *builder) shape(sum uint64) int32 {
	i, ok := b.shapes[sum]
	if !ok {
		i = int32(len(b.out.Shapes))
		b.shapes[sum] = i
		b.out.Shapes = append(b.out.Shapes, sum)
	}
	return i
}

func (b *builder) atom(name string) int32 {
	i, ok := b.atoms[name]
	if !ok {
		i = int32(len(b.out.Atoms))
		b.atoms[name] = i
		b.out.Atoms = append(b.out.Atoms, name)
	}
	return i
}

func (c *coder) block(list []ast.Stmt) {
	for i, stmt := range list {
		c.stmt(stmt, i == 0)
	}
}

func (c *coder) stmt(n ast.Stmt, first bool) {
	i := len(c.body.Stmts)
	line, column := c.s.place(n.Pos())
	toLine, endColumn := c.s.place(n.End())
	if toLine > line {
		text, _, _ := bytes.Cut(c.s.text[c.s.tok.Offset(n.Pos()):], []byte("\n"))
		endColumn = column + int32(utf8.RuneCount(bytes.TrimRight(text, " \t\r")))
	}
	exit, ends := c.exit(n)
	c.body.Stmts = append(c.body.Stmts, facts.Stmt{First: first, Exit: exit, Ends: ends, Line: line, Column: column, EndColumn: endColumn, ToLine: toLine})
	c.leaves = append(c.leaves, nil)
	c.shapes = append(c.shapes, new(shape))
	known := len(c.around)
	switch n.(type) {
	case *ast.ForStmt, *ast.RangeStmt:
		c.around = append(c.around, scope{stmt: i, loop: true})
	case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
		c.around = append(c.around, scope{stmt: i})
	}
	c.node(i, n)
	c.around = c.around[:known]
	c.body.Stmts[i].Inner = int32(len(c.body.Stmts) - i - 1)
}

// exit finds the statement that a return, a jump or a deferred call reaches.
func (c *coder) exit(n ast.Stmt) (facts.Exit, int32) {
	exit := facts.Returns
	loop := false
	switch n := n.(type) {
	case *ast.ReturnStmt:
	case *ast.DeferStmt:
		exit = facts.Defers
	case *ast.BranchStmt:
		if n.Label != nil {
			return facts.Jumps, 0
		}
		exit, loop = facts.Jumps, n.Tok == token.CONTINUE
	default:
		return facts.Stays, 0
	}
	for _, s := range slices.Backward(c.around) {
		if s.function == (exit != facts.Jumps) && (s.loop || !loop) {
			return exit, int32(s.stmt) + 1
		}
	}
	return exit, 0
}

// sets notes that statement i gives a variable that exists already a new value.
func (c *coder) sets(i int, targets ...ast.Expr) {
	for _, e := range targets {
		id, ok := e.(*ast.Ident)
		if !ok {
			continue
		}
		v, ok := c.b.Info.Uses[id].(*types.Var)
		if stmt := &c.body.Stmts[i]; ok && !packageLevel(v) && !slices.Contains(stmt.Sets, c.local(v)) {
			stmt.Sets = append(stmt.Sets, c.local(v))
		}
	}
}

// node adds a node to statement i. The statements in its blocks become statements of their own.
func (c *coder) node(i int, root ast.Node) {
	shape := c.shapes[i]
	ast.Inspect(root, func(x ast.Node) bool {
		if x == nil {
			shape.add(")")
			return true
		}
		switch x := x.(type) {
		case *ast.ParenExpr:
			c.node(i, x.X)
			return false
		case *ast.FuncLit:
			c.node(i, x.Type)
			c.around = append(c.around, scope{stmt: i, function: true})
			c.node(i, x.Body)
			c.around = c.around[:len(c.around)-1]
			return false
		case *ast.BlockStmt:
			shape.add(fmt.Sprintf("{%d}", len(x.List)))
			c.block(x.List)
			return false
		case *ast.CaseClause, *ast.CommClause:
			c.clause(i, x)
			return false
		case *ast.TypeSwitchStmt:
			c.typeSwitch(x)
		case *ast.AssignStmt:
			c.sets(i, x.Lhs...)
		case *ast.IncDecStmt:
			c.sets(i, x.X)
		case *ast.RangeStmt:
			c.sets(i, x.Key, x.Value)
		case *ast.KeyValueExpr:
			if id, ok := x.Key.(*ast.Ident); ok {
				if v, ok := c.b.Info.Uses[id].(*types.Var); ok && v.IsField() {
					shape.add("key")
					c.leaves[i] = append(c.leaves[i], c.b.atom("key "+c.field(v)))
					c.body.Stmts[i].Size += 2
					c.node(i, x.Value)
					return false
				}
			}
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok {
				if _, ok := c.b.Info.Uses[id].(*types.PkgName); ok {
					c.node(i, x.Sel) // written like a name of the package itself
					return false
				}
			}
		}
		size, _ := weight(x)
		c.body.Stmts[i].Size += int32(size)
		switch x := x.(type) {
		case *ast.Ident:
			shape.add("x")
			c.leaves[i] = append(c.leaves[i], c.name(x))
			return true
		case *ast.BasicLit:
			shape.add("x")
			c.leaves[i] = append(c.leaves[i], c.b.atom(short(x.Value)))
			return true
		}
		shape.add("(" + reflect.TypeOf(x).Elem().Name() + operator(x))
		return true
	})
}

// clause: a case holds its statements without a block around them.
func (c *coder) clause(i int, n ast.Node) {
	switch n := n.(type) {
	case *ast.CaseClause:
		c.shapes[i].add(fmt.Sprintf("case %d {%d}", len(n.List), len(n.Body)))
		for _, e := range n.List {
			c.node(i, e)
		}
		c.block(n.Body)
	case *ast.CommClause:
		c.shapes[i].add(fmt.Sprintf("comm {%d}", len(n.Body)))
		if n.Comm != nil {
			c.node(i, n.Comm)
		}
		c.block(n.Body)
	}
}

// typeSwitch gives the variable of `switch x := y.(type)` one number, although it is another
// object in each case.
func (c *coder) typeSwitch(n *ast.TypeSwitchStmt) {
	assign, ok := n.Assign.(*ast.AssignStmt)
	if !ok {
		return
	}
	id := assign.Lhs[0].(*ast.Ident)
	v := c.fresh(id.Name, "")
	c.switched[id] = v
	for _, clause := range n.Body.List {
		if o := c.b.Info.Implicits[clause]; o != nil {
			c.locals[o] = v
		}
	}
}

func (c *coder) fresh(name, typ string) int32 {
	c.body.Locals = append(c.body.Locals, facts.Local{Name: c.b.atom(name), Type: c.b.atom(typ)})
	return int32(len(c.body.Locals) - 1)
}

func (c *coder) local(o types.Object) int32 {
	i, ok := c.locals[o]
	if !ok {
		i = c.fresh(o.Name(), canon(o.Type()))
		c.locals[o] = i
	}
	return i
}

// name gives a local as a negative number and everything else as an atom.
func (c *coder) name(id *ast.Ident) int32 {
	if v, ok := c.switched[id]; ok {
		return -1 - v
	}
	o := c.b.Info.ObjectOf(id)
	if o == nil {
		return c.b.atom(id.Name) // C.x
	}
	name := o.Name()
	if v, ok := o.(*types.Var); ok && v.IsField() {
		return c.b.atom("field " + c.field(v))
	}
	if symbol := c.b.symbol(o); symbol != "" {
		name = symbol
	} else if packageLevel(o) {
		name = o.Pkg().Path() + "." + name
	}
	switch o := o.(type) {
	case *types.Builtin:
		return c.b.atom("func " + name)
	case *types.Func:
		if name == o.Name() {
			name = o.Origin().FullName()
		}
		return c.b.atom("func " + name)
	case *types.TypeName:
		if o.Pkg() == nil || packageLevel(o) {
			return c.b.atom("type " + name)
		}
	}
	if o.Pkg() == nil || packageLevel(o) {
		return c.b.atom(name)
	}
	return -1 - c.local(o)
}

// field names a field with its type if that belongs to the project.
func (c *coder) field(v *types.Var) string {
	if symbol := c.b.symbol(v); symbol != "" {
		return symbol
	}
	return v.Name()
}

// short keeps the start of a long literal and, after a zero byte, a hash of the whole.
func short(literal string) string {
	if len(literal) < longAtom {
		return literal
	}
	sum := sha256.Sum256([]byte(literal))
	return strings.ToValidUTF8(literal[:longAtom/2], "") + "…\x00" + hex.EncodeToString(sum[:8])
}
