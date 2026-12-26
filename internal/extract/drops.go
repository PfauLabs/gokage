package extract

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/facts"
)

// drops writes down where the production code of a file throws an error away.
func (b *builder) drops(s *source) {
	for _, d := range s.ast.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		if fn.Doc != nil {
			s.docs[fn.Doc] = true
		}
		from := b.key(b.symbol(b.Info.Defs[fn.Name]))
		b.responses(s, from, fn)
		// Of the functions around the current node.
		results := []*types.Tuple{b.Info.Defs[fn.Name].(*types.Func).Signature().Results()}
		bodies := []*ast.BlockStmt{fn.Body}
		var stack []ast.Node
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if n == nil {
				if _, ok := stack[len(stack)-1].(*ast.FuncLit); ok {
					results, bodies = results[:len(results)-1], bodies[:len(bodies)-1]
				}
				stack = stack[:len(stack)-1]
				return true
			}
			known := len(b.out.Drops)
			switch n := n.(type) {
			case *ast.FuncLit:
				sig, _ := b.Info.TypeOf(n).(*types.Signature)
				results, bodies = append(results, sig.Results()), append(bodies, n.Body)
			case *ast.AssignStmt:
				b.blank(s, from, fn, n)
			case *ast.ExprStmt:
				b.unchecked(s, from, fn, n, n.X)
				b.unflushed(s, from, fn, n, n.X)
				b.unread(s, from, fn, n, n.X)
				b.once(s, from, fn, n, bodies[len(bodies)-1], results[len(results)-1])
			case *ast.DeferStmt:
				if !b.checkedToo(fn, n.Call) {
					b.unchecked(s, from, fn, n, n.Call)
				}
				b.unflushed(s, from, fn, n, n.Call)
				b.deferred(s, from, n, bodies[len(bodies)-1], results[len(results)-1])
				b.early(s, from, n, bodies[len(bodies)-1], results[len(results)-1])
			case *ast.GoStmt:
				b.unchecked(s, from, fn, n, n.Call)
			case *ast.ForStmt:
				if n.Cond != nil && !b.failsAfter(stack, n) {
					b.unasked(s, from, fn, n, b.searches(stack, n))
				}
			case *ast.IfStmt:
				b.replaced(s, from, n)
			case *ast.BlockStmt:
				b.ignored(s, from, fn, n.List, results[len(results)-1])
				b.stale(s, from, n.List)
			case *ast.CaseClause:
				b.ignored(s, from, fn, n.Body, results[len(results)-1])
				b.stale(s, from, n.Body)
			case *ast.CommClause:
				b.ignored(s, from, fn, n.Body, results[len(results)-1])
			}
			for i := range b.out.Drops[known:] {
				d := &b.out.Drops[known+i]
				d.CanReturn = slices.ContainsFunc(results, returnsError)
				if d.Kind == facts.Unasked || d.Kind == facts.Deferred { // the literal around it has the result
					d.CanReturn = returnsError(results[len(results)-1])
				}
				d.Explained = d.Explained || fn.Doc != nil && tolerant.MatchString(fn.Doc.Text()) || s.branchExplained(stack) ||
					d.Kind == facts.Ignored && damaged.MatchString(fn.Doc.Text()) ||
					d.Kind == facts.Ignored && b.visitsFiles(stack)
				var late bool
				d.Leaving, late = b.leaving(stack)
				d.Late = d.Late && late
				d.Leaving = d.Leaving || late && !d.Late
				if d.Restores && d.Leaving {
					at, call := renaming(n)
					d.Restores = call != nil && b.clearedBefore(stack, at, call)
				}
				d.Tells = b.tellsErrors(bodies[len(bodies)-1])
				if d.Kind == facts.Blank || d.Kind == facts.Unchecked {
					if text, at := b.announced(stack, n); at != nil {
						d.Announces, d.AnnouncedAt = text, b.span(at.Pos(), at.End())
					}
				}
			}
			stack = append(stack, n)
			return true
		})
	}
}

func returnsError(results *types.Tuple) bool {
	return results.Len() > 0 && types.Identical(results.At(results.Len()-1).Type(), errorType)
}

var failure = regexp.MustCompile(`(?i)\b(err|errors?|fail\w*|ignor\w+|best[- ]effort|falls? back|fallback|invalid|malformed|unparsable|unknown|missing|optional|cannot|can't)\b`)

// tolerant finds promises of a function to go on after a failure. "Returns an error if" is none.
var tolerant = regexp.MustCompile(`(?i)\b(ignor\w+|best[- ]effort|falls? back|fallback|non-?fatal|optional(ly)?|expected to fail|may fail)\b`)

// damaged: the doc comment knows that the data may not decode.
var damaged = regexp.MustCompile(`(?i)\b(malformed|corrupt\w*|unparsable|undecodable|garbage|damaged)\b`)

// visitsFiles tells whether the innermost function is a callback of filepath.WalkDir, where
// nil means to go on with the next file.
func (b *builder) visitsFiles(stack []ast.Node) bool {
	for _, n := range slices.Backward(stack) {
		if lit, ok := n.(*ast.FuncLit); ok {
			return slices.ContainsFunc(lit.Type.Params.List, func(f *ast.Field) bool {
				t := b.Info.TypeOf(f.Type)
				return isNamed(t, "io/fs", "DirEntry") || isNamed(t, "io/fs", "FileInfo")
			})
		}
	}
	return false
}

// branchExplained looks at the comments above the if statements around a statement.
func (s *source) branchExplained(stack []ast.Node) bool {
	for _, n := range stack {
		branch, ok := n.(*ast.IfStmt)
		if !ok {
			continue
		}
		for _, g := range s.ast.Comments {
			if s.line(g.End()) == s.line(branch.Pos())-1 && s.alone(g) && failure.MatchString(g.Text()) {
				return true
			}
		}
	}
	return false
}

// blank: `_ = f()` and `v, _ := f()`.
func (b *builder) blank(s *source, from facts.Key, fn *ast.FuncDecl, a *ast.AssignStmt) {
	if len(a.Rhs) != 1 {
		return
	}
	call, ok := ast.Unparen(a.Rhs[0]).(*ast.CallExpr)
	if !ok || b.Info.Types[call.Fun].IsType() || b.prints(call) || b.writesMemory(fn, call) {
		return
	}
	last := len(a.Lhs) - 1 // the place of an error; errors.AsType gives one as a value first
	if id, ok := a.Lhs[last].(*ast.Ident); !ok || id.Name != "_" {
		return
	}
	t := b.Info.TypeOf(call)
	if tuple, ok := t.(*types.Tuple); ok {
		t = tuple.At(last).Type()
	}
	if !isError(t) {
		return
	}
	kind := facts.Blank
	checked, nilUsed, nilAt := false, "", 0
	for i, left := range a.Lhs {
		id, ok := left.(*ast.Ident)
		if ok && id.Name == "_" {
			continue
		}
		kind = facts.Partial
		checked = checked || ok && b.tested(fn, b.Info.ObjectOf(id), a.End())
		if ok && nilUsed == "" && b.pointsInto(fn, b.Info.ObjectOf(id), a.End()) {
			nilUsed, nilAt = id.Name, i
		}
	}
	b.drop(s, kind, from, a, a, call)
	d := &b.out.Drops[len(b.out.Drops)-1]
	d.Checked, d.NilUsed, d.NilAt = checked, nilUsed, int32(nilAt)
	d.Shown = b.shownLater(fn, a, call)
	d.Late = !b.checkedToo(fn, call)
	b.around(s, d, fn, a, call)
	d.Outer = slices.ContainsFunc(call.Args, func(arg ast.Expr) bool { return b.fromOutside(fn, arg) })
	d.Fixed = b.takesText(call) && !d.Outer
	if d.Func != facts.None { // with nothing to work on, it would fail in every run
		d.Fixed = len(call.Args) > 0 && !slices.ContainsFunc(call.Args, func(arg ast.Expr) bool { return !b.Info.Types[arg].IsNil() })
	}
}

// unchecked: `f()`, `defer f()` and `go f()`. Printing is left out.
func (b *builder) unchecked(s *source, from facts.Key, fn *ast.FuncDecl, at ast.Stmt, x ast.Expr) {
	call, ok := ast.Unparen(x).(*ast.CallExpr)
	if !ok || b.Info.Types[call.Fun].IsType() || b.prints(call) {
		return
	}
	callee := b.callee(call)
	if callee == nil || callee.Pkg() == nil || callee.Pkg().Path() == "fmt" || !returnsError(callee.Signature().Results()) || b.writesMemory(fn, call) {
		return
	}
	kind := facts.Unchecked
	if _, ok := at.(*ast.GoStmt); ok {
		if kind = facts.Spawned; !b.Own(callee.Pkg()) {
			return
		}
	}
	b.drop(s, kind, from, at, at, call)
	d := &b.out.Drops[len(b.out.Drops)-1]
	d.Shown = b.shownLater(fn, at, call)
	d.Late = !b.checkedToo(fn, call)
	b.around(s, d, fn, at, call)
}

// shownLater tells whether a later call gets the same path or file and is checked, as in
// `os.Mkdir(dir)` before `os.Create(filepath.Join(dir, name))`.
func (b *builder) shownLater(fn *ast.FuncDecl, at ast.Stmt, call *ast.CallExpr) bool {
	named := map[types.Object]bool{}
	name := func(n ast.Node) {
		ast.Inspect(n, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				switch v := b.Info.Uses[id].(type) {
				case *types.Var:
					if isString(v.Type()) || isNamed(v.Type(), "os", "File") {
						named[v] = true
					}
				case *types.Const:
					if isString(v.Type()) {
						named[v] = true
					}
				}
			}
			return true
		})
	}
	name(call)
	if len(named) == 0 {
		return false
	}
	ast.Inspect(fn, func(n ast.Node) bool { // `dir := filepath.Dir(file)` is made for the file
		if a, ok := n.(*ast.AssignStmt); ok && len(a.Lhs) == 1 && len(a.Rhs) == 1 && a.End() < at.Pos() {
			id, isName := a.Lhs[0].(*ast.Ident)
			made, isCall := a.Rhs[0].(*ast.CallExpr)
			if isName && isCall && named[b.Info.ObjectOf(id)] && calleeName(made) != nil && calleeName(made).Name == "Dir" {
				name(made)
			}
		}
		return true
	})
	mentions := func(n ast.Node) bool {
		return contains(n, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			return ok && named[b.Info.Uses[id]]
		})
	}
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		if n == nil || found || n.End() <= at.End() {
			return false
		}
		if n.Pos() < at.End() {
			return true
		}
		var made []ast.Expr
		switch n := n.(type) {
		case *ast.AssignStmt:
			last, ok := n.Lhs[len(n.Lhs)-1].(*ast.Ident)
			if made = n.Rhs; !ok || last.Name == "_" || len(made) != 1 {
				return true
			}
			// `file := filepath.Join(dir, name)` is about the same path.
			if v, ok := b.Info.ObjectOf(last).(*types.Var); ok && isString(v.Type()) && mentions(made[0]) {
				named[v] = true
			}
		case *ast.ReturnStmt:
			made = n.Results
		}
		for _, x := range made {
			later, ok := ast.Unparen(x).(*ast.CallExpr)
			found = found || ok && b.Info.TypeOf(later) != nil && b.givesErrorCall(later) && mentions(later)
		}
		return !found
	})
	return found
}

// givesErrorCall tells whether the last result of a call is an error that the call has met, not
// one that the code makes there, as fmt.Errorf does.
func (b *builder) givesErrorCall(call *ast.CallExpr) bool {
	fn := b.callee(call)
	return fn != nil && fn.Pkg() != nil && returnsError(fn.Signature().Results()) && !b.makesError(call)
}

// makesError tells whether a call makes an error or wraps one, unlike one that does something
// and may fail.
func (b *builder) makesError(call *ast.CallExpr) bool {
	fn := b.callee(call)
	if fn == nil {
		return true // a function value: nobody knows
	}
	if fn.Pkg() == nil || fn.Pkg().Path() == "fmt" || fn.Pkg().Path() == "errors" || fn.Signature().Results().Len() == 1 && makesErrors.MatchString(fn.Name()) {
		return true
	}
	return slices.ContainsFunc(call.Args, func(arg ast.Expr) bool { return isError(b.Info.TypeOf(arg)) })
}

var makesErrors = regexp.MustCompile(`Err|^err|[Ww]rap|^[Ff]ail|^[Ii]nvalid`)

// writesMemory tells whether the writer that a method belongs to stands on a buffer or a terminal.
func (b *builder) writesMemory(fn *ast.FuncDecl, call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	o, _ := b.Info.Uses[id].(*types.Var)
	made := b.madeBy(fn, o)
	return made != nil && b.cannotLose(fn, made)
}

// checkedToo: `defer w.Close()` stands beside `if err := w.Close(); err != nil`, and only helps
// when something else has failed.
func (b *builder) checkedToo(fn *ast.FuncDecl, deferred *ast.CallExpr) bool {
	sel, ok := deferred.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && b.Info.Uses[id] != nil && b.keepsError(fn, b.Info.Uses[id], sel.Sel.Name)
}

// keepsError tells whether the function assigns the error of a method of x, or returns it.
func (b *builder) keepsError(fn *ast.FuncDecl, x types.Object, method string) bool {
	calls := func(e ast.Expr) bool {
		call, ok := ast.Unparen(e).(*ast.CallExpr)
		if !ok {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		return ok && sel.Sel.Name == method && b.isVar(sel.X, x)
	}
	return contains(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			last, ok := n.Lhs[len(n.Lhs)-1].(*ast.Ident)
			return !(ok && last.Name == "_") && slices.ContainsFunc(n.Rhs, calls)
		case *ast.ReturnStmt:
			return slices.ContainsFunc(n.Results, calls)
		}
		return false
	})
}

// prints: os.Stdout.Write(text).
func (b *builder) prints(call *ast.CallExpr) bool {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	on, ok := ast.Unparen(sel.X).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	o := b.Info.Uses[on.Sel]
	return o != nil && o.Pkg() != nil && o.Pkg().Path() == "os" && (o.Name() == "Stdout" || o.Name() == "Stderr")
}

// leaving tells whether a statement runs because something else has failed: in a branch that
// ends with an error or a panic, or late, in a deferred function.
func (b *builder) leaving(stack []ast.Node) (failed, late bool) {
	for i, n := range slices.Backward(stack) {
		switch n := n.(type) {
		case *ast.FuncLit:
			if i > 1 {
				_, late = stack[i-2].(*ast.DeferStmt)
			}
			return false, late
		case *ast.IfStmt:
			if i+1 < len(stack) && stack[i+1] == n.Body && (b.fails(n.Body.List) || b.asksForError(n.Cond)) {
				return true, false
			}
		case *ast.CaseClause:
			if b.fails(n.Body) {
				return true, false
			}
		}
	}
	return false, false
}

// asksForError finds `err != nil` and `errors.Is(err, ErrX)` in a condition, but not
// `os.IsNotExist(err)`.
func (b *builder) asksForError(cond ast.Expr) bool {
	found, missing := false, false
	ast.Inspect(cond, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BinaryExpr:
			found = found || n.Op == token.NEQ && isError(b.Info.TypeOf(n.X)) && b.Info.Types[n.Y].IsNil()
		case *ast.CallExpr:
			found = found || b.callee(n) != nil && slices.ContainsFunc(n.Args, func(arg ast.Expr) bool { return isError(b.Info.TypeOf(arg)) })
		case *ast.Ident: // something that is not there yet is made next
			missing = missing || strings.Contains(n.Name, "NotExist") || strings.Contains(n.Name, "NotFound")
		}
		return true
	})
	return found && !missing
}

// fails tells whether statements end with `return err` or a panic.
func (b *builder) fails(list []ast.Stmt) bool {
	if len(list) == 0 {
		return false
	}
	switch last := list[len(list)-1].(type) {
	case *ast.ReturnStmt:
		return b.returnsFailure(last)
	case *ast.ExprStmt:
		call, ok := last.X.(*ast.CallExpr)
		return ok && b.callee(call) == nil && calleeName(call) != nil && calleeName(call).Name == "panic"
	}
	return false
}

func (b *builder) givesError(ret *ast.ReturnStmt) bool {
	if len(ret.Results) == 0 {
		return false
	}
	last := ret.Results[len(ret.Results)-1]
	t := b.Info.TypeOf(last)
	if tuple, ok := t.(*types.Tuple); ok && tuple.Len() > 0 { // return f()
		t = tuple.At(tuple.Len() - 1).Type()
	}
	return isError(t) && !b.Info.Types[last].IsNil()
}

// returnsFailure tells whether a return statement surely gives an error. `return s.save()` may
// give nil.
func (b *builder) returnsFailure(ret *ast.ReturnStmt) bool {
	if !b.givesError(ret) {
		return false
	}
	call, ok := ast.Unparen(ret.Results[len(ret.Results)-1]).(*ast.CallExpr)
	return !ok || b.makesError(call)
}

// tellsErrors tells whether a function returns an error anywhere, literals inside not counted.
func (b *builder) tellsErrors(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			found = found || b.givesError(n)
		}
		return !found
	})
	return found
}

// takesText: the call has arguments of type string.
func (b *builder) takesText(call *ast.CallExpr) bool {
	return slices.ContainsFunc(call.Args, func(arg ast.Expr) bool {
		tv := b.Info.Types[arg]
		return tv.Type != nil && isString(tv.Type)
	})
}

var absent = regexp.MustCompile(`(?i)\b(not found|no such|does not exist|doesn't exist)\b`)

// claims tells whether the block returns a text that says what is wrong without a look at the
// error.
func claims(body *ast.BlockStmt) bool {
	return contains(body, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		return ok && lit.Kind == token.STRING && absent.MatchString(lit.Value)
	})
}

// pointsInto tells whether code after a place needs the pointer, interface or function in a
// variable not to be nil, before the variable gets another value.
func (b *builder) pointsInto(fn ast.Node, o types.Object, after token.Pos) bool {
	if o == nil {
		return false
	}
	if isNamed(o.Type(), "os", "File") { // its methods give an error for nil
		return false
	}
	switch o.Type().Underlying().(type) {
	case *types.Pointer, *types.Interface, *types.Signature:
	default:
		return false
	}
	is := func(e ast.Expr) bool {
		id, ok := ast.Unparen(e).(*ast.Ident)
		return ok && b.Info.ObjectOf(id) == o
	}
	found, over := false, false
	var look func(n ast.Node) bool
	look = func(n ast.Node) bool {
		if n == nil || found || over || n.End() < after {
			return false
		}
		if n.Pos() < after {
			return true
		}
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, e := range n.Rhs { // `n = n.next` reads n first
				ast.Inspect(e, look)
			}
			// On another path the old value may live on, which is left alone.
			over = over || slices.ContainsFunc(n.Lhs, is)
		case *ast.SelectorExpr:
			found = is(n.X)
		case *ast.StarExpr:
			found = is(n.X)
		case *ast.CallExpr:
			found = is(n.Fun)
		}
		return !found && !over
	}
	ast.Inspect(fn, look)
	return found
}

// tested tells whether code after a place branches on the variable: compares it with nil or a
// constant, or uses it as a condition.
func (b *builder) tested(fn ast.Node, o types.Object, after token.Pos) bool {
	is := func(e ast.Expr) bool {
		e = ast.Unparen(e)
		if call, ok := e.(*ast.CallExpr); ok && len(call.Args) == 1 && b.Info.Types[call.Fun].IsBuiltin() {
			e = call.Args[0] // len(v) == 0
		}
		id, ok := e.(*ast.Ident)
		return ok && b.Info.Uses[id] == o
	}
	fixed := func(e ast.Expr) bool { tv := b.Info.Types[e]; return tv.IsNil() || tv.Value != nil }
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		if n == nil || found || n.End() < after {
			return false
		}
		switch n := n.(type) {
		case *ast.BinaryExpr:
			found = is(n.X) && fixed(n.Y) || is(n.Y) && fixed(n.X) || (n.Op == token.LAND || n.Op == token.LOR) && (is(n.X) || is(n.Y))
		case *ast.UnaryExpr:
			found = n.Op == token.NOT && is(n.X)
		case *ast.IfStmt:
			found = is(n.Cond)
		case *ast.SwitchStmt:
			found = n.Tag != nil && is(n.Tag)
		}
		return !found
	})
	return found
}

var errorType = types.Universe.Lookup("error").Type()

func isError(t types.Type) bool {
	return t != nil && types.Implements(t, errorType.Underlying().(*types.Interface))
}

// ignored: `if err != nil { return nil }` in a function that could return err, and
// `if err != nil {}`.
func (b *builder) ignored(s *source, from facts.Key, fn *ast.FuncDecl, list []ast.Stmt, results *types.Tuple) {
	for i, stmt := range list {
		branch, ok := stmt.(*ast.IfStmt)
		if !ok || branch.Else != nil {
			continue
		}
		err := b.comparedToNil(branch.Cond)
		if err == nil || !b.succeeds(branch.Body, results) || b.uses(branch.Body, err) {
			continue
		}
		var before ast.Stmt
		switch {
		case branch.Init != nil:
			before = branch.Init
		case i > 0:
			before = list[i-1]
		}
		if call := b.assigned(before, err); call != nil {
			kind := facts.Ignored
			if len(branch.Body.List) == 0 {
				kind = facts.Skipped
			}
			b.drop(s, kind, from, branch, before, call)
			if d := &b.out.Drops[len(b.out.Drops)-1]; kind == facts.Ignored {
				d.Answers, d.Claims = b.answers(branch.Body), claims(branch.Body)
				d.Hands = b.handsOver(branch.Body, call)
				d.Shown = b.decodedAgain(fn, call)
				d.Nearby = b.checkedNearby(fn, call)
				d.Zero = len(branch.Body.List[0].(*ast.ReturnStmt).Results) > 1
			}
		}
	}
}

// decodedAgain tells whether every caller of an unexported function gives the data that failed
// here to the same decoder, and looks at the error there.
func (b *builder) decodedAgain(fn *ast.FuncDecl, call *ast.CallExpr) bool {
	o, _ := b.Info.Defs[fn.Name].(*types.Func)
	decoder := b.callee(call)
	if o == nil || o.Exported() || decoder == nil {
		return false
	}
	at := -1 // the parameter with the data
	for i := range o.Signature().Params().Len() {
		if slices.ContainsFunc(call.Args, func(arg ast.Expr) bool { return b.isVar(arg, o.Signature().Params().At(i)) }) {
			at = i
			break
		}
	}
	if at < 0 {
		return false
	}
	calls, again := 0, 0
	for _, f := range b.Files {
		for _, d := range f.Decls {
			caller, ok := d.(*ast.FuncDecl)
			if !ok || caller.Body == nil || strings.HasSuffix(b.Fset.File(f.FileStart).Name(), "_test.go") {
				continue
			}
			ast.Inspect(caller.Body, func(n ast.Node) bool {
				to, ok := n.(*ast.CallExpr)
				if !ok || b.callee(to) != o || at >= len(to.Args) {
					return true
				}
				calls++
				id, ok := ast.Unparen(to.Args[at]).(*ast.Ident)
				if v, isVar := b.Info.Uses[id].(*types.Var); ok && isVar && b.checksDecoder(caller, decoder, v) {
					again++
				}
				return true
			})
		}
	}
	return calls > 0 && calls == again
}

func (b *builder) isVar(x ast.Expr, v types.Object) bool {
	id, ok := ast.Unparen(x).(*ast.Ident)
	return ok && b.Info.Uses[id] == v
}

// checksDecoder tells whether a function gives a variable to the decoder and keeps the error.
func (b *builder) checksDecoder(fn *ast.FuncDecl, decoder *types.Func, data *types.Var) bool {
	return contains(fn.Body, func(n ast.Node) bool {
		a, ok := n.(*ast.AssignStmt)
		if !ok || len(a.Rhs) != 1 {
			return false
		}
		call, ok := ast.Unparen(a.Rhs[0]).(*ast.CallExpr)
		last, named := a.Lhs[len(a.Lhs)-1].(*ast.Ident)
		return ok && named && last.Name != "_" && b.callee(call) == decoder &&
			slices.ContainsFunc(call.Args, func(arg ast.Expr) bool { return b.isVar(arg, data) })
	})
}

// comparedToNil gives the error variable of `err != nil`.
func (b *builder) comparedToNil(cond ast.Expr) types.Object {
	c, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	if !ok || c.Op != token.NEQ || !b.Info.Types[c.Y].IsNil() {
		return nil
	}
	id, ok := c.X.(*ast.Ident)
	if !ok {
		return nil
	}
	if o, ok := b.Info.Uses[id].(*types.Var); ok && isError(o.Type()) {
		return o
	}
	return nil
}

// succeeds tells whether the block only reports success: it is empty, or one return with a nil
// error where the function has one to give.
func (b *builder) succeeds(body *ast.BlockStmt, results *types.Tuple) bool {
	if len(body.List) == 0 {
		return true
	}
	ret, ok := body.List[0].(*ast.ReturnStmt)
	return ok && len(body.List) == 1 && returnsError(results) && len(ret.Results) == results.Len() &&
		b.Info.Types[ret.Results[len(ret.Results)-1]].IsNil()
}

// answers finds a value that somebody chose for the failure: `return false, nil`, `return 0, nil`
// or `return &Usage{}, nil`.
func (b *builder) answers(body *ast.BlockStmt) bool {
	results := body.List[0].(*ast.ReturnStmt).Results
	return slices.ContainsFunc(results[:len(results)-1], func(x ast.Expr) bool {
		if u, ok := ast.Unparen(x).(*ast.UnaryExpr); ok {
			x = u.X
		}
		if lit, ok := ast.Unparen(x).(*ast.CompositeLit); ok {
			_, isStruct := structOf(b.Info.TypeOf(lit))
			return isStruct
		}
		return b.Info.Types[x].Value != nil
	})
}

// handsOver tells whether the block returns something that the call has got, as in
// `if json.Unmarshal(raw, &v) != nil { return string(raw), nil }`.
func (b *builder) handsOver(body *ast.BlockStmt, call *ast.CallExpr) bool {
	return slices.ContainsFunc(call.Args, func(arg ast.Expr) bool {
		id, ok := ast.Unparen(arg).(*ast.Ident)
		return ok && b.Info.Uses[id] != nil && b.uses(body, b.Info.Uses[id])
	})
}

func (b *builder) uses(n ast.Node, o types.Object) bool {
	return contains(n, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		return ok && b.Info.Uses[id] == o
	})
}

// assigned gives the call whose error the statement stores in err.
func (b *builder) assigned(stmt ast.Stmt, err types.Object) *ast.CallExpr {
	a, ok := stmt.(*ast.AssignStmt)
	if !ok || len(a.Rhs) != 1 {
		return nil
	}
	id, ok := a.Lhs[len(a.Lhs)-1].(*ast.Ident)
	if !ok || b.Info.ObjectOf(id) != err {
		return nil
	}
	call, _ := ast.Unparen(a.Rhs[0]).(*ast.CallExpr)
	return call
}

// drop writes one lost error down. first is the statement that makes the error, at the one
// that loses it; often they are the same.
func (b *builder) drop(s *source, kind facts.DropKind, from facts.Key, at, first ast.Stmt, call *ast.CallExpr) {
	d := facts.Drop{Kind: kind, From: from, Pos: b.span(at.Pos(), at.End()), Code: s.code(at.Pos(), at.End()),
		Func: facts.None, Explained: s.explained(first, at)}
	if fn := b.callee(call); fn != nil {
		fn = fn.Origin()
		d.Callee = fn.FullName()
		if symbol := b.symbol(fn); symbol != "" {
			d.Callee, d.Func = symbol, b.key(symbol)
			for i, arg := range call.Args {
				if value := b.Info.Types[arg].Value; value != nil {
					d.Consts = append(d.Consts, facts.SafeArg{Param: int32(i), Value: value.ExactString()})
				}
			}
		}
	}
	b.out.Drops = append(b.out.Drops, d)
}

// explained tells whether a comment stands above, in or beside the statements.
func (s *source) explained(first, last ast.Node) bool {
	return s.commented(first, last, func(string) bool { return true })
}

// excused does the same for an error that is lost by mistake more often than on purpose. The
// comment has to speak of a failure: "remove the old ones" only says what the code does.
func (s *source) excused(first, last ast.Node) bool {
	return s.commented(first, last, func(text string) bool { return failure.MatchString(text) || tolerant.MatchString(text) })
}

func (s *source) commented(first, last ast.Node, says func(string) bool) bool {
	from, to := s.line(first.Pos()), s.line(last.End())
	for _, g := range s.ast.Comments {
		start, end := s.line(g.Pos()), s.line(g.End())
		if s.docs[g] {
			continue // says what the function does; drops has its own look at it
		}
		if start <= to && end >= from-1 && !addressed.MatchString(g.List[0].Text) {
			// A comment behind the line above belongs to that line.
			if (end >= from || s.alone(g)) && says(g.Text()) {
				return true
			}
		}
	}
	return false
}

func (s *source) alone(g *ast.CommentGroup) bool {
	start := s.tok.Offset(s.tok.LineStart(s.line(g.Pos())))
	for _, c := range s.text[start:s.tok.Offset(g.Pos())] {
		if c != ' ' && c != '\t' {
			return false
		}
	}
	return true
}
