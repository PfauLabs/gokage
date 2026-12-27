package extract

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// registered notes what a file does with the metrics of Prometheus and the commands of cobra in fields
// and package variables. Both do nothing until the code adds them somewhere.
func (b *builder) registered(s *source) {
	note := func(v *types.Var, how facts.RegisteredHow, n ast.Node) {
		if symbol := b.symbol(v); symbol != "" {
			b.out.Registered = append(b.out.Registered, facts.Registered{Var: b.key(symbol), How: how, Pos: b.span(n.Pos(), n.End())})
		}
	}
	var stack []ast.Node
	ast.Inspect(s.ast, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		switch n := n.(type) {
		case *ast.Ident:
			if v, ok := b.Info.Uses[n].(*types.Var); ok && waits(v.Type()) {
				note(v, b.onWaiting(stack, n), n)
			}
		case *ast.ValueSpec:
			for i, name := range n.Names {
				if v, ok := b.Info.Defs[name].(*types.Var); ok && waits(v.Type()) && len(n.Values) > 0 {
					how := facts.Elsewhere
					if len(n.Values) == len(n.Names) && b.makesWaiting(n.Values[i]) {
						how = facts.Made
					}
					note(v, how, name)
				}
			}
		}
		stack = append(stack, n)
		return true
	})
}

// waits tells whether a value of the type does nothing until something else knows it.
func waits(t types.Type) bool { return isMetric(t) || isNamed(t, facts.Cobra, "Command") }

// onWaiting tells what the code does with a metric or a command.
func (b *builder) onWaiting(stack []ast.Node, id *ast.Ident) facts.RegisteredHow {
	var x ast.Expr = id
	for _, n := range slices.Backward(stack) {
		switch up := n.(type) {
		case *ast.ParenExpr:
			x = up
			continue
		case *ast.SelectorExpr:
			if up.Sel == x { // m.requests
				x = up
				continue
			}
			// A command that runs, or a metric that somebody collects by hand, needs nobody else.
			name := up.Sel.Name
			if name == "Describe" || name == "Collect" || name == "Write" || strings.HasPrefix(name, "Execute") || strings.HasPrefix(name, "Run") && !b.isSet(stack, up) {
				return facts.Elsewhere
			}
			return facts.Used
		case *ast.AssignStmt:
			if i := slices.Index(up.Lhs, x); i >= 0 && len(up.Lhs) == len(up.Rhs) && b.makesWaiting(up.Rhs[i]) {
				return facts.Made
			}
		case *ast.KeyValueExpr:
			if up.Key == x && b.makesWaiting(up.Value) {
				return facts.Made
			}
		case *ast.BinaryExpr:
			if b.Info.Types[up.X].IsNil() || b.Info.Types[up.Y].IsNil() {
				return facts.Used
			}
		}
		return facts.Elsewhere
	}
	return facts.Elsewhere
}

// isSet tells whether an expression is the left side of an assignment.
func (b *builder) isSet(stack []ast.Node, x ast.Expr) bool {
	return slices.ContainsFunc(stack, func(n ast.Node) bool {
		a, ok := n.(*ast.AssignStmt)
		return ok && slices.Contains(a.Lhs, x)
	})
}

// makesWaiting: prometheus.NewCounter(...) or &cobra.Command{...}. The functions of promauto register
// what they make.
func (b *builder) makesWaiting(e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.CallExpr:
		fn := b.callee(e)
		return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == facts.Prometheus && strings.HasPrefix(fn.Name(), "New")
	case *ast.UnaryExpr:
		_, ok := e.X.(*ast.CompositeLit)
		return ok && e.Op == token.AND
	}
	return b.Info.Types[e].IsNil()
}
