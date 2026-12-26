package extract

import (
	"go/ast"
	"go/types"
	"slices"
)

const prometheus = "github.com/prometheus/client_golang/prometheus"

// metrics notes the metrics of Prometheus that code does more with than to register them.
func (b *builder) metrics(s *source) {
	var stack []ast.Node
	ast.Inspect(s.ast, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if id, ok := n.(*ast.Ident); ok {
			if v, ok := b.Info.Uses[id].(*types.Var); ok && isMetric(v.Type()) && !b.onlyRegisters(stack, id) {
				if symbol := b.symbol(v); symbol != "" {
					b.out.Fed = append(b.out.Fed, b.key(symbol))
				}
			}
		}
		stack = append(stack, n)
		return true
	})
}

func isMetric(t types.Type) bool {
	return slices.ContainsFunc([]string{"Counter", "Gauge", "Histogram", "Summary", "CounterVec", "GaugeVec", "HistogramVec", "SummaryVec"},
		func(name string) bool { return isNamed(t, prometheus, name) })
}

// onlyRegisters tells whether a use of a metric gives it a value, registers it, lists it among the
// collectors or lets it describe itself.
func (b *builder) onlyRegisters(stack []ast.Node, id *ast.Ident) bool {
	var x ast.Expr = id
	i := len(stack) - 1
	for ; i >= 0; i-- {
		switch up := stack[i].(type) {
		case *ast.SelectorExpr:
			if up.Sel == x || up.Sel == id && x == id { // m.requests
				x = up
				continue
			}
			return up.Sel.Name == "Describe" || up.Sel.Name == "Collect"
		case *ast.ParenExpr:
			x = up
			continue
		case *ast.AssignStmt:
			return slices.Contains(up.Lhs, x)
		case *ast.KeyValueExpr:
			if up.Key == x {
				return true
			}
			x = up
			continue
		case *ast.ValueSpec:
			return slices.Contains(up.Names, id)
		case *ast.CompositeLit:
			t := b.Info.TypeOf(up)
			if list, ok := t.Underlying().(*types.Slice); ok {
				return isNamed(list.Elem(), prometheus, "Collector")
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
