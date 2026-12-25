package extract

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"

	"github.com/PfauLabs/gokage/internal/facts"
)

// earlier finds names of a thing that was put aside: backup, oldPath, origMod, d.stashed. "old"
// inside of a word, as in folder, is none.
var earlier = regexp.MustCompile(`(?i:backup|stash)|\b(old|orig|prev|saved)|[a-z](Old|Orig|Prev|Saved)`)

// restores tells whether a call puts something back or moves it on: `os.Rename(backup, path)`.
// Without it the user is left with neither.
func (b *builder) restores(call *ast.CallExpr) bool {
	fn := b.callee(call)
	return fn != nil && fn.FullName() == "os.Rename" && contains(call.Args[0], func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		return ok && earlier.MatchString(id.Name)
	})
}

// renaming gives the statement and the call of `_ = os.Rename(a, b)` or `os.Rename(a, b)`.
func renaming(n ast.Node) (ast.Stmt, *ast.CallExpr) {
	switch n := n.(type) {
	case *ast.AssignStmt:
		call, _ := ast.Unparen(n.Rhs[0]).(*ast.CallExpr)
		return n, call
	case *ast.ExprStmt:
		call, _ := ast.Unparen(n.X).(*ast.CallExpr)
		return n, call
	}
	return nil, nil
}

// clearedBefore tells whether the statement before one that renames removes what is at the new place.
func (b *builder) clearedBefore(stack []ast.Node, at ast.Stmt, call *ast.CallExpr) bool {
	list := listAround(stack)
	i := slices.Index(list, at)
	return i > 0 && len(call.Args) == 2 && contains(list[i-1], func(n ast.Node) bool {
		remove, ok := n.(*ast.CallExpr)
		if !ok || len(remove.Args) != 1 {
			return false
		}
		fn := b.callee(remove)
		return fn != nil && (fn.FullName() == "os.Remove" || fn.FullName() == "os.RemoveAll") && types.ExprString(remove.Args[0]) == types.ExprString(call.Args[1])
	})
}

// kept tells whether the function also hands out what a call was to write: a later statement
// returns it or stores it in a field. The file is a copy then.
func (b *builder) kept(fn *ast.FuncDecl, call *ast.CallExpr) bool {
	callee := b.callee(call)
	if callee == nil || callee.FullName() != "os.WriteFile" || len(call.Args) != 3 {
		return false
	}
	data := ast.Unparen(call.Args[1])
	if as, ok := data.(*ast.CallExpr); ok && len(as.Args) == 1 && b.Info.Types[as.Fun].IsType() { // []byte(text)
		data = ast.Unparen(as.Args[0])
	}
	id, ok := data.(*ast.Ident)
	if !ok {
		return false
	}
	v := b.Info.Uses[id]
	return v != nil && contains(fn.Body, func(n ast.Node) bool {
		if n == nil || n.Pos() < call.End() {
			return false
		}
		switch n := n.(type) {
		case *ast.ReturnStmt:
			return b.uses(n, v)
		case *ast.AssignStmt:
			_, field := n.Lhs[0].(*ast.SelectorExpr)
			return field && b.uses(n, v)
		}
		return false
	})
}

var changes = regexp.MustCompile(`(?i)\b(insert|update|delete|replace|merge|call|create|drop|alter|truncate|nextval|setval)\b`)

// onlyReads tells whether a transaction that is committed here has asked for data and changed
// none, as far as the function shows it.
func (b *builder) onlyReads(fn *ast.FuncDecl, commit *ast.CallExpr) bool {
	sel, ok := commit.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Commit" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	tx, _ := b.Info.Uses[id].(*types.Var)
	if b.madeBy(fn, tx) == nil {
		return false
	}
	asks := false
	known := map[*ast.Ident]bool{}
	writes := contains(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			if on, ok := n.X.(*ast.Ident); ok && b.Info.Uses[on] == tx {
				known[on] = true
				switch n.Sel.Name {
				case "Query", "QueryRow", "QueryContext", "QueryRowContext":
					asks = true
				case "Commit", "Rollback":
				default:
					return true
				}
			}
		case *ast.AssignStmt:
			for _, left := range n.Lhs {
				if on, ok := left.(*ast.Ident); ok {
					known[on] = true
				}
			}
		case *ast.Ident: // somebody else gets the transaction
			return b.Info.Uses[n] == tx && !known[n]
		case *ast.BasicLit:
			return n.Kind == token.STRING && changes.MatchString(n.Value)
		}
		return false
	})
	return asks && !writes
}

// told tells whether the function says something when the call that made the rows fails: it calls
// somebody in the branch after `rows, err := db.Query()`, as a handler does. Or it asks other rows
// for their error.
func (b *builder) told(fn *ast.FuncDecl, rows *types.Var, made *ast.CallExpr) bool {
	if contains(fn.Body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Err" {
			return false
		}
		id, ok := sel.X.(*ast.Ident)
		return ok && b.Info.Uses[id] != rows && types.Identical(b.Info.TypeOf(id), rows.Type())
	}) {
		return true
	}
	var err types.Object
	found, over := false, false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if found || over {
			return false
		}
		switch n := n.(type) {
		case *ast.AssignStmt:
			if len(n.Rhs) == 1 && ast.Unparen(n.Rhs[0]) == made {
				if id, ok := n.Lhs[len(n.Lhs)-1].(*ast.Ident); ok {
					err = b.Info.ObjectOf(id)
				}
			}
		case *ast.IfStmt:
			if err != nil && n.Pos() > made.End() && b.comparedToNil(n.Cond) == err {
				over = true
				found = contains(n.Body, func(n ast.Node) bool { _, ok := n.(*ast.CallExpr); return ok })
			}
		}
		return true
	})
	return found
}

// searches tells whether a loop looks for one thing: it returns what it has found, and the
// function answers with nothing after the loop.
func (b *builder) searches(stack []ast.Node, loop *ast.ForStmt) bool {
	ret, ok := after(stack, loop).(*ast.ReturnStmt)
	if !ok || slices.ContainsFunc(ret.Results, func(x ast.Expr) bool {
		tv := b.Info.Types[x]
		return !tv.IsNil() && (tv.Value == nil || !isZero(tv.Value))
	}) {
		return false
	}
	return contains(loop.Body, func(n ast.Node) bool {
		ret, ok := n.(*ast.ReturnStmt)
		return ok && !b.returnsFailure(ret)
	})
}

// after gives the statement behind another one in the same list.
func after(stack []ast.Node, stmt ast.Stmt) ast.Stmt {
	list := listAround(stack)
	if i := slices.Index(list, stmt); i >= 0 && i+1 < len(list) {
		return list[i+1]
	}
	return nil
}

func listAround(stack []ast.Node) []ast.Stmt {
	switch around := stack[len(stack)-1].(type) {
	case *ast.BlockStmt:
		return around.List
	case *ast.CaseClause:
		return around.Body
	}
	return nil
}

// fromOutside tells whether a text may be anything: a parameter, a field that is read from a file
// or from the environment, or one that the function has put together. Other fields and the results of
// other functions have been looked at more often than not.
func (b *builder) fromOutside(fn *ast.FuncDecl, x ast.Expr) bool {
	tv := b.Info.Types[x]
	if tv.Value != nil || tv.Type == nil || !isString(tv.Type) {
		return false
	}
	switch x := ast.Unparen(x).(type) {
	case *ast.BinaryExpr:
		return true
	case *ast.CallExpr:
		callee := b.callee(x)
		return callee != nil && (callee.FullName() == "fmt.Sprintf" || callee.FullName() == "os.Getenv")
	case *ast.IndexExpr: // os.Args[1]
		return true
	case *ast.SelectorExpr:
		return b.hasTag(x)
	case *ast.Ident:
		v, _ := b.Info.Uses[x].(*types.Var)
		if v == nil {
			return false
		}
		if v.Kind() == types.ParamVar {
			return true
		}
		if made := b.assignedTo(fn, v); made != nil {
			_, name := made.(*ast.Ident)
			return !name && b.fromOutside(fn, made)
		}
		return v.Pkg() != nil && v.Parent() != v.Pkg().Scope() // of a range, or filled through its address
	}
	return false
}

// hasTag: the field is filled from somewhere else.
func (b *builder) hasTag(sel *ast.SelectorExpr) bool {
	s := b.Info.Selections[sel]
	if s == nil || s.Kind() != types.FieldVal {
		return false
	}
	field := s.Obj()
	st, ok := structOf(b.Info.TypeOf(sel.X))
	if !ok {
		return false
	}
	for i := range st.NumFields() {
		if st.Field(i) == field {
			return st.Tag(i) != ""
		}
	}
	return false
}

// assignedTo gives the last single value that a function gives a variable, nil if there is none.
func (b *builder) assignedTo(fn *ast.FuncDecl, v *types.Var) ast.Expr {
	var value ast.Expr
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if a, ok := n.(*ast.AssignStmt); ok {
			for i, left := range a.Lhs {
				if id, ok := left.(*ast.Ident); ok && b.Info.ObjectOf(id) == v {
					value = a.Rhs[min(i, len(a.Rhs)-1)]
				}
			}
		}
		return true
	})
	return value
}

// checkedNearby tells whether the function returns the error of another call of the same function.
func (b *builder) checkedNearby(fn *ast.FuncDecl, call *ast.CallExpr) bool {
	callee := b.callee(call)
	if callee == nil {
		return false
	}
	same := func(x ast.Expr) bool {
		other, ok := ast.Unparen(x).(*ast.CallExpr)
		return ok && other != call && b.callee(other) == callee
	}
	inList := func(list []ast.Stmt) bool {
		for i, stmt := range list {
			switch stmt := stmt.(type) {
			case *ast.ReturnStmt:
				if len(stmt.Results) > 0 && same(stmt.Results[len(stmt.Results)-1]) {
					return true
				}
			case *ast.IfStmt:
				before := stmt.Init
				if before == nil && i > 0 {
					before = list[i-1]
				}
				a, ok := before.(*ast.AssignStmt)
				if ok && len(a.Rhs) == 1 && same(a.Rhs[0]) && b.comparedToNil(stmt.Cond) != nil && b.fails(stmt.Body.List) {
					return true
				}
			}
		}
		return false
	}
	return contains(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BlockStmt:
			return inList(n.List)
		case *ast.CaseClause:
			return inList(n.Body)
		}
		return false
	})
}

// around writes down what the rest of the function says about a call that may lose something.
func (b *builder) around(s *source, d *facts.Drop, fn *ast.FuncDecl, at ast.Stmt, call *ast.CallExpr) {
	d.Restores = b.restores(call)
	if d.Restores {
		d.Explained = s.excused(at, at)
	}
	d.Kept = b.kept(fn, call) || b.onlyReads(fn, call)
	d.Nearby = b.checkedNearby(fn, call)
}
