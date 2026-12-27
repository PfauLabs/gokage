package extract

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/PfauLabs/gokage/internal/facts"
)

// channels notes what a file does with the channels in fields and package variables.
func (b *builder) channels(s *source) {
	var stack []ast.Node
	ast.Inspect(s.ast, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if id, ok := n.(*ast.Ident); ok {
			if v, ok := b.Info.Uses[id].(*types.Var); ok && isChannel(v.Type()) {
				if symbol := b.symbol(v); symbol != "" {
					if how := b.onChannel(stack, id); how != 0 {
						b.out.Channels = append(b.out.Channels, facts.ChannelUse{Var: b.key(symbol), How: how, Pos: b.span(id.Pos(), id.End())})
					}
				}
			}
		}
		switch n := n.(type) {
		case *ast.ValueSpec: // a variable may start with what time.Tick returns
			for i, name := range n.Names {
				if v, ok := b.Info.Defs[name].(*types.Var); ok && isChannel(v.Type()) && b.symbol(v) != "" && len(n.Values) > 0 &&
					(len(n.Values) != len(n.Names) || !b.isNewChannel(n.Values[i])) {
					b.out.Channels = append(b.out.Channels, facts.ChannelUse{Var: b.key(b.symbol(v)), How: facts.ChannelElsewhere, Pos: b.span(name.Pos(), name.End())})
				}
			}
		case *ast.CompositeLit:
			b.givenChannels(n)
		case *ast.CallExpr:
			b.convertedChannels(n)
		}
		stack = append(stack, n)
		return true
	})
}

// givenChannels finds the channels that a literal without the names of the fields takes from elsewhere.
func (b *builder) givenChannels(lit *ast.CompositeLit) {
	fields, ok := b.Info.TypeOf(lit).Underlying().(*types.Struct)
	if !ok {
		return
	}
	for i, e := range lit.Elts {
		if _, named := e.(*ast.KeyValueExpr); named || !isChannel(fields.Field(i).Type()) || b.isNewChannel(e) {
			continue
		}
		if symbol := b.symbol(fields.Field(i)); symbol != "" {
			b.out.Channels = append(b.out.Channels, facts.ChannelUse{Var: b.key(symbol), How: facts.ChannelElsewhere, Pos: b.span(e.Pos(), e.End())})
		}
	}
}

// convertedChannels: `T(x)` for two structs with the same fields. What is in those of one is in those of the
// other.
func (b *builder) convertedChannels(call *ast.CallExpr) {
	if len(call.Args) != 1 || !b.Info.Types[call.Fun].IsType() {
		return
	}
	for _, t := range []types.Type{b.Info.TypeOf(call.Fun), b.Info.TypeOf(call.Args[0])} {
		if p, ok := t.Underlying().(*types.Pointer); ok {
			t = p.Elem()
		}
		fields, ok := t.Underlying().(*types.Struct)
		if !ok {
			return
		}
		for f := range fields.Fields() {
			if symbol := b.symbol(f); symbol != "" && isChannel(f.Type()) {
				b.out.Channels = append(b.out.Channels, facts.ChannelUse{Var: b.key(symbol), How: facts.ChannelElsewhere, Pos: b.span(call.Pos(), call.End())})
			}
		}
	}
}

func isChannel(t types.Type) bool {
	_, ok := t.Underlying().(*types.Chan)
	return ok
}

// onChannel tells what the code does with a channel, 0 if it only looks whether there is one.
func (b *builder) onChannel(stack []ast.Node, id *ast.Ident) facts.ChannelHow {
	var x ast.Expr = id
	for _, n := range slices.Backward(stack) {
		switch up := n.(type) {
		case *ast.SelectorExpr:
			if up.Sel != x {
				return facts.ChannelElsewhere
			}
			x = up
			continue
		case *ast.ParenExpr:
			x = up
			continue
		case *ast.UnaryExpr:
			if up.Op == token.ARROW {
				return facts.ChannelReceive
			}
		case *ast.RangeStmt:
			if up.X == x {
				return facts.ChannelReceive
			}
		case *ast.SendStmt:
			if up.Chan == x {
				return facts.ChannelSend
			}
		case *ast.AssignStmt:
			if i := slices.Index(up.Lhs, x); i >= 0 && len(up.Lhs) == len(up.Rhs) && b.isNewChannel(up.Rhs[i]) {
				return facts.ChannelMake
			}
		case *ast.KeyValueExpr:
			if up.Key == x && b.isNewChannel(up.Value) {
				return facts.ChannelMake
			}
		case *ast.BinaryExpr:
			if b.Info.Types[up.X].IsNil() || b.Info.Types[up.Y].IsNil() {
				return 0
			}
		case *ast.CallExpr:
			if f, ok := up.Fun.(*ast.Ident); ok {
				if _, ok := b.Info.Uses[f].(*types.Builtin); ok {
					switch f.Name {
					case "close":
						return facts.ChannelClose
					case "len", "cap":
						return 0
					}
				}
			}
		}
		return facts.ChannelElsewhere
	}
	return facts.ChannelElsewhere
}

// isNewChannel: `make(chan T)` or nil.
func (b *builder) isNewChannel(e ast.Expr) bool {
	if b.Info.Types[e].IsNil() {
		return true
	}
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	f, ok := call.Fun.(*ast.Ident)
	if !ok {
		return false
	}
	_, ok = b.Info.Uses[f].(*types.Builtin)
	return ok && f.Name == "make"
}
