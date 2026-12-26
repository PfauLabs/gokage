package extract

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"regexp"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// locks writes down where a function uses the fields of a struct that has a mutex, and the methods
// of such a struct that it calls, with what it holds at that place.
func (b *builder) locks(s *source, from facts.Key, fn *ast.FuncDecl) {
	w := &lockWalker{b: b, s: s, from: from, fresh: map[types.Object]bool{}}
	w.assumed = fn.Doc != nil && holdsAlready.MatchString(fn.Doc.Text()) || strings.HasSuffix(fn.Name.Name, "Locked") || strings.HasSuffix(fn.Name.Name, "Unsafe")
	w.setsUp = makes(b.Info.Defs[fn.Name].(*types.Func).Signature().Results()) || setsUp.MatchString(fn.Name.Name)
	w.findFresh(fn.Body)
	w.block(fn.Body.List, held{})
}

// holdsAlready finds a promise in a doc comment: "must be called with mu held", "the caller holds
// the lock".
var holdsAlready = regexp.MustCompile(`(?i)\b(held|holds?|holding|locked|not (goroutine|thread|concurrency)[- ]safe|not safe for concurrent|under (the )?(lock|\w*mu))\b`)

// setsUp finds functions that run before anybody else has the value.
var setsUp = regexp.MustCompile(`^(?i:new|init|with|setup|provision|recover|restore|load|decode|unmarshal|open|configure|build|make|create|start|run|serve|listen)`)

// makes tells whether a function gives a struct with a mutex, or an option for one: a function.
func makes(results *types.Tuple) bool {
	for v := range results.Variables() {
		if st, ok := structOf(v.Type()); ok && guards(st) > 0 {
			return true
		}
		if _, ok := v.Type().Underlying().(*types.Signature); ok {
			return true
		}
	}
	return false
}

// held maps the owner of a mutex, as written, to how it is held: 1 for reading, 2 for writing.
type held map[string]uint8

type lockWalker struct {
	b    *builder
	s    *source
	from facts.Key
	// fresh are the local variables with a struct that the function has made itself.
	fresh   map[types.Object]bool
	assumed bool
	// setsUp: the function makes a value or gets it ready.
	setsUp bool
	// spawned: the code runs in a goroutine of its own.
	spawned bool
}

func (w *lockWalker) findFresh(body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		a, ok := n.(*ast.AssignStmt)
		if !ok || a.Tok != token.DEFINE || len(a.Lhs) != len(a.Rhs) {
			return true
		}
		for i, left := range a.Lhs {
			x := ast.Unparen(a.Rhs[i])
			if u, ok := x.(*ast.UnaryExpr); ok && u.Op == token.AND {
				x = u.X
			}
			_, isLit := x.(*ast.CompositeLit)
			if call, ok := x.(*ast.CallExpr); ok && calleeName(call) != nil {
				name := calleeName(call).Name
				isLit = name == "new" || strings.HasPrefix(strings.ToLower(name), "new") || strings.HasPrefix(strings.ToLower(name), "clone") || strings.HasPrefix(strings.ToLower(name), "copy")
			}
			// `shard := &cache.shards[i]` is a part of something fresh.
			if id, ok := left.(*ast.Ident); ok && (isLit || w.fresh[w.root(x)]) {
				w.fresh[w.b.Info.Defs[id]] = true
			}
		}
		return true
	})
}

// block walks through statements in their order and gives what is held after them, and whether the
// end is reached.
func (w *lockWalker) block(list []ast.Stmt, h held) (held, bool) {
	h = maps.Clone(h)
	for _, stmt := range list {
		var open bool
		if h, open = w.stmt(stmt, h); !open {
			return h, false
		}
	}
	return h, true
}

func (w *lockWalker) stmt(stmt ast.Stmt, h held) (held, bool) {
	switch stmt := stmt.(type) {
	case nil:
	case *ast.ExprStmt:
		if owner, op := w.lockCall(stmt.X); op != "" {
			switch op {
			case "Lock":
				h[owner] = 2
			case "RLock":
				h[owner] = 1
			case "Unlock", "RUnlock":
				delete(h, owner)
			}
			return h, true
		}
		w.expr(stmt.X, h, false)
		if call, ok := stmt.X.(*ast.CallExpr); ok && w.b.callee(call) == nil && calleeName(call) != nil && calleeName(call).Name == "panic" {
			return h, false
		}
	case *ast.DeferStmt:
		if _, op := w.lockCall(stmt.Call); op != "" {
			return h, true
		}
		w.expr(stmt.Call, h, false)
	case *ast.GoStmt:
		for _, arg := range stmt.Call.Args {
			w.expr(arg, h, false)
		}
		if lit, ok := stmt.Call.Fun.(*ast.FuncLit); ok {
			inner := *w
			inner.spawned, inner.assumed = true, false
			inner.block(lit.Body.List, held{})
		} else {
			w.call(stmt.Call, held{}, true)
		}
	case *ast.AssignStmt:
		for _, x := range stmt.Rhs {
			w.expr(x, h, false)
		}
		for _, x := range stmt.Lhs {
			w.expr(x, h, stmt.Tok != token.DEFINE)
		}
	case *ast.IncDecStmt:
		w.expr(stmt.X, h, true)
	case *ast.BlockStmt:
		return w.block(stmt.List, h)
	case *ast.LabeledStmt:
		return w.stmt(stmt.Stmt, h)
	case *ast.IfStmt:
		h, _ = w.stmt(stmt.Init, h)
		w.expr(stmt.Cond, h, false)
		then, open := w.block(stmt.Body.List, h)
		other, otherOpen := h, true
		if stmt.Else != nil {
			other, otherOpen = w.stmt(stmt.Else, maps.Clone(h))
		}
		switch {
		case open && otherOpen:
			return both(then, other), true
		case open:
			return then, true
		case otherOpen:
			return other, true
		}
		return h, false
	case *ast.ForStmt:
		h, _ = w.stmt(stmt.Init, h)
		if stmt.Cond != nil {
			w.expr(stmt.Cond, h, false)
		}
		after, _ := w.block(stmt.Body.List, h)
		w.stmt(stmt.Post, maps.Clone(after))
		return h, true
	case *ast.RangeStmt:
		w.expr(stmt.X, h, false)
		w.block(stmt.Body.List, h)
	case *ast.SwitchStmt:
		h, _ = w.stmt(stmt.Init, h)
		if stmt.Tag != nil {
			w.expr(stmt.Tag, h, false)
		}
		return w.clauses(stmt.Body, h)
	case *ast.TypeSwitchStmt:
		h, _ = w.stmt(stmt.Init, h)
		w.stmt(stmt.Assign, h)
		return w.clauses(stmt.Body, h)
	case *ast.SelectStmt:
		return w.clauses(stmt.Body, h)
	case *ast.ReturnStmt:
		for _, x := range stmt.Results {
			w.expr(x, h, false)
		}
		return h, false
	case *ast.BranchStmt:
		return h, false
	case *ast.SendStmt:
		w.expr(stmt.Chan, h, false)
		w.expr(stmt.Value, h, false)
	case *ast.DeclStmt:
		ast.Inspect(stmt, func(n ast.Node) bool {
			if x, ok := n.(ast.Expr); ok {
				w.expr(x, h, false)
				return false
			}
			return true
		})
	}
	return h, true
}

func both(a, b held) held {
	out := held{}
	for k, v := range a {
		if other, ok := b[k]; ok {
			out[k] = min(v, other)
		}
	}
	return out
}

func (w *lockWalker) clauses(body *ast.BlockStmt, h held) (held, bool) {
	var after held
	open, hasDefault := false, false
	for _, clause := range body.List {
		var list []ast.Stmt
		switch clause := clause.(type) {
		case *ast.CaseClause:
			for _, x := range clause.List {
				w.expr(x, h, false)
			}
			list, hasDefault = clause.Body, hasDefault || clause.List == nil
		case *ast.CommClause:
			state := maps.Clone(h)
			w.stmt(clause.Comm, state)
			list, hasDefault = clause.Body, true
		}
		end, goesOn := w.block(list, h)
		if last := len(list) - 1; last >= 0 && !goesOn {
			if branch, ok := list[last].(*ast.BranchStmt); ok && branch.Tok == token.BREAK {
				goesOn = true
			}
		}
		if goesOn {
			if after == nil {
				after = end
			} else {
				after = both(after, end)
			}
			open = true
		}
	}
	if !hasDefault {
		if after == nil {
			after = h
		} else {
			after = both(after, h)
		}
		open = true
	}
	if after == nil {
		after = h
	}
	return after, open
}

// lockCall finds `x.mu.Lock()`, and gives x as written and the operation. With an embedded mutex it
// is `x.Lock()`.
func (w *lockWalker) lockCall(x ast.Expr) (owner, op string) {
	call, ok := ast.Unparen(x).(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return "", ""
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", ""
	}
	fn := w.b.callee(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "sync" {
		return "", ""
	}
	switch fn.Name() {
	case "Lock", "RLock", "Unlock", "RUnlock":
	default:
		return "", ""
	}
	if isMutex(w.b.Info.TypeOf(sel.X)) {
		mu, ok := ast.Unparen(sel.X).(*ast.SelectorExpr)
		if !ok {
			return types.ExprString(sel.X) + "$", fn.Name() // a mutex on its own
		}
		return types.ExprString(mu.X), fn.Name()
	}
	return types.ExprString(sel.X), fn.Name()
}

func isMutex(t types.Type) bool {
	return isNamed(t, "sync", "Mutex") || isNamed(t, "sync", "RWMutex")
}

// guard counts the mutexes among the fields of a struct.
func guards(st *types.Struct) (n int) {
	for f := range st.Fields() {
		if isMutex(f.Type()) {
			n++
		}
	}
	return n
}

// expr looks at the uses of fields in an expression.
func (w *lockWalker) expr(x ast.Expr, h held, write bool) {
	switch x := x.(type) {
	case nil:
	case *ast.ParenExpr:
		w.expr(x.X, h, write)
	case *ast.SelectorExpr:
		w.field(x, h, write)
		w.expr(x.X, h, false)
	case *ast.IndexExpr: // `x.m[k] = v` writes to what the field holds
		w.expr(x.X, h, write)
		w.expr(x.Index, h, false)
	case *ast.StarExpr:
		w.expr(x.X, h, false)
	case *ast.UnaryExpr:
		at := len(w.b.out.Guarded)
		w.expr(x.X, h, false)
		if _, ok := ast.Unparen(x.X).(*ast.SelectorExpr); ok && x.Op == token.AND && at < len(w.b.out.Guarded) {
			w.b.out.Guarded[at].Address = true
		}
	case *ast.CallExpr:
		if id, ok := x.Fun.(*ast.Ident); ok && w.b.Info.Types[x.Fun].IsBuiltin() && (id.Name == "delete" || id.Name == "clear") {
			w.expr(x.Args[0], h, true)
			for _, arg := range x.Args[1:] {
				w.expr(arg, h, false)
			}
			return
		}
		w.call(x, h, false)
		if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
			w.expr(sel.X, h, false)
			if s := w.b.Info.Selections[sel]; s != nil && s.Kind() == types.FieldVal {
				w.field(sel, h, false)
			}
		} else {
			w.expr(x.Fun, h, false)
		}
		for _, arg := range x.Args {
			w.expr(arg, h, false)
		}
	case *ast.FuncLit: // runs now or later; without `go` in front it mostly runs here
		inner := *w
		inner.block(x.Body.List, h)
	default:
		ast.Inspect(x, func(n ast.Node) bool {
			if n == x {
				return true
			}
			if e, ok := n.(ast.Expr); ok {
				w.expr(e, h, false)
				return false
			}
			return true
		})
	}
}

// field writes the use of a field down, if its struct has a mutex.
func (w *lockWalker) field(sel *ast.SelectorExpr, h held, write bool) {
	s := w.b.Info.Selections[sel]
	if s == nil || s.Kind() != types.FieldVal || len(s.Index()) != 1 {
		return
	}
	st, ok := structOf(w.b.Info.TypeOf(sel.X))
	if !ok || guards(st) != 1 {
		return
	}
	v := s.Obj().(*types.Var)
	if syncs(v.Type()) {
		return
	}
	symbol := w.b.symbol(v)
	if symbol == "" {
		return
	}
	owner := types.ExprString(sel.X)
	w.b.out.Guarded = append(w.b.out.Guarded, facts.Guarded{From: w.from, Field: w.b.key(symbol), Write: write, Held: h[owner], Other: h[owner] == 0 && len(h) > 0, Assumed: w.assumed,
		OnReceiver: w.onReceiver(sel.X), Fresh: w.isFresh(sel.X) || w.setsUp && !w.spawned, Spawned: w.spawned, Pos: w.b.span(sel.Pos(), sel.End()), Explained: w.s.explained(sel, sel)})
}

// syncs: the type takes care of itself.
func syncs(t types.Type) bool {
	n := namedOf(t)
	if n != nil && n.Obj().Pkg() != nil && (n.Obj().Pkg().Path() == "sync" || n.Obj().Pkg().Path() == "sync/atomic") {
		return true
	}
	_, isChan := t.Underlying().(*types.Chan)
	return isChan
}

func (w *lockWalker) root(x ast.Expr) types.Object {
	for {
		switch y := ast.Unparen(x).(type) {
		case *ast.SelectorExpr:
			x = y.X
		case *ast.IndexExpr:
			x = y.X
		case *ast.StarExpr:
			x = y.X
		case *ast.Ident:
			return w.b.Info.ObjectOf(y)
		default:
			return nil
		}
	}
}

func (w *lockWalker) isFresh(x ast.Expr) bool { return w.fresh[w.root(x)] }

func (w *lockWalker) onReceiver(x ast.Expr) bool {
	id, ok := ast.Unparen(x).(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := w.b.Info.Uses[id].(*types.Var)
	return ok && v.Kind() == types.RecvVar
}

// call writes down the call of a method whose struct has a mutex.
func (w *lockWalker) call(call *ast.CallExpr, h held, spawned bool) {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return
	}
	fn := w.b.callee(call)
	if fn == nil || fn.Signature().Recv() == nil || !w.b.ours(fn) {
		return
	}
	st, ok := structOf(fn.Signature().Recv().Type())
	if !ok || guards(st) != 1 {
		return
	}
	w.b.out.LockCalls = append(w.b.out.LockCalls, facts.LockCall{From: w.from, Func: w.b.key(w.b.symbol(fn.Origin())), Held: h[types.ExprString(sel.X)],
		Assumed: w.assumed && w.onReceiver(sel.X), OnReceiver: w.onReceiver(sel.X) && !w.spawned && !spawned, Fresh: w.isFresh(sel.X) && !w.spawned && !spawned})
}
