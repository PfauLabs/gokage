package extract

import (
	"go/ast"
	"go/types"
	"slices"

	"github.com/PfauLabs/gokage/internal/facts"
)

// metrics notes the metrics of Prometheus that code does more with than to register them.
func (b *builder) metrics(s *source) {
	ast.PreorderStack(s.ast, nil, func(n ast.Node, stack []ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if v, ok := b.Info.Uses[id].(*types.Var); ok && isMetric(v.Type()) && !b.onlyRegisters(stack, id) {
				if symbol := b.symbol(v); symbol != "" {
					b.out.Fed = append(b.out.Fed, b.key(symbol))
				}
			}
		}
		return true
	})
}

func isMetric(t types.Type) bool {
	return slices.ContainsFunc(facts.Metrics, func(name string) bool { return isNamed(t, facts.Prometheus, name) })
}

// onlyRegisters tells whether a use of a metric gives it a value, registers it, lists it among the
// collectors or lets it describe itself.
func (b *builder) onlyRegisters(stack []ast.Node, id *ast.Ident) bool {
	var x ast.Expr = id
	for _, n := range slices.Backward(stack) {
		switch up := n.(type) {
		case *ast.SelectorExpr:
			if up.Sel == x { // m.requests
				x = up
				continue
			}
			return up.Sel.Name == "Describe" || up.Sel.Name == "Collect"
		case *ast.ParenExpr:
			x = up
			continue
		case *ast.AssignStmt:
			i := slices.Index(up.Lhs, x)
			return i >= 0 && !(len(up.Lhs) == len(up.Rhs) && b.isGiven(up.Rhs[i]))
		case *ast.KeyValueExpr:
			if up.Key == x {
				if b.Info.Types[up.Key].IsValue() {
					return false // a key of a map, not the name of a field
				}
				return !b.isGiven(up.Value)
			}
			x = up
			continue
		case *ast.ValueSpec:
			return slices.Contains(up.Names, id)
		case *ast.CompositeLit:
			t := b.Info.TypeOf(up)
			if list, ok := t.Underlying().(*types.Slice); ok {
				return isNamed(list.Elem(), facts.Prometheus, "Collector")
			}
			return false
		case *ast.CallExpr:
			name := calleeName(up)
			return name != nil && (name.Name == "Register" || name.Name == "MustRegister" || name.Name == "Unregister" || name.Name == "Collector")
		case *ast.Field:
			return true
		default:
			return false
		}
	}
	return false
}

// isGiven: the value is a variable, so that whoever made it may update it as well.
func (b *builder) isGiven(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	_, ok = b.Info.Uses[id].(*types.Var)
	return ok
}
