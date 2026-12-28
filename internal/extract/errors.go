package extract

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"iter"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/ssa"

	"github.com/PfauLabs/gokage/internal/facts"
)

// errorFacts follows errors through the functions of a package.
type errorFacts struct {
	*procs
	// calls, compared, branches and returns find syntax by the place that the SSA form keeps:
	// the parenthesis of a call, the operator of a comparison, the word "return".
	calls    map[token.Pos]*ast.CallExpr
	compared map[token.Pos]*ast.BinaryExpr
	// together lists the calls that are operands of one chain of &&, for each of them.
	together map[token.Pos][]*ast.CallExpr
	branches map[token.Pos]*ast.IfStmt
	returns  map[token.Pos]*ast.ReturnStmt
	erasures map[*ssa.Call]int32
	// patterns holds the constant patterns of regular expressions in package variables.
	patterns map[*ssa.Global]string
	// remarks holds the comments of package variables.
	remarks map[types.Object]string
}

// errorFlow writes down what production code does with errors. All calls must have sites.
func (p *procs) errorFlow(sources []*source, functions []*ssa.Function) {
	e := &errorFacts{procs: p, calls: map[token.Pos]*ast.CallExpr{}, compared: map[token.Pos]*ast.BinaryExpr{}, together: map[token.Pos][]*ast.CallExpr{},
		branches: map[token.Pos]*ast.IfStmt{}, returns: map[token.Pos]*ast.ReturnStmt{},
		erasures: map[*ssa.Call]int32{}, patterns: map[*ssa.Global]string{}, remarks: map[types.Object]string{}}
	for _, s := range sources {
		if !s.test {
			e.index(s.ast)
		}
	}
	for _, f := range functions {
		if f.Name() == "init" && f.Synthetic != "" {
			e.variables(f)
		}
	}
	for _, f := range functions {
		if !e.inTest(f.Pos()) {
			e.function(f)
		}
	}
}

func (e *errorFacts) index(f *ast.File) {
	for _, d := range f.Decls {
		if group, ok := d.(*ast.GenDecl); ok {
			for _, spec := range group.Specs {
				if v, ok := spec.(*ast.ValueSpec); ok {
					for _, name := range v.Names {
						e.remarks[e.Info.Defs[name]] = group.Doc.Text() + v.Doc.Text() + v.Comment.Text()
					}
				}
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			e.calls[n.Lparen] = n
		case *ast.BinaryExpr:
			e.compared[n.OpPos] = n
			if n.Op == token.LAND {
				all := operands(n)
				for _, call := range all {
					if e.together[call.Lparen] == nil { // else a longer chain has it
						e.together[call.Lparen] = all
					}
				}
			}
		case *ast.ReturnStmt:
			e.returns[n.Return] = n
		case *ast.IfStmt:
			ast.Inspect(n.Cond, func(c ast.Node) bool {
				if c, ok := c.(*ast.BinaryExpr); ok {
					e.branches[c.OpPos] = n
				}
				return true
			})
		}
		return true
	})
}

// operands gives the calls in a chain of &&.
func operands(x ast.Expr) []*ast.CallExpr {
	switch x := ast.Unparen(x).(type) {
	case *ast.CallExpr:
		return []*ast.CallExpr{x}
	case *ast.BinaryExpr:
		if x.Op == token.LAND {
			return append(operands(x.X), operands(x.Y)...)
		}
	}
	return nil
}

// alsoSearched gives the constants that the other searches in the condition look for.
func (e *errorFacts) alsoSearched(p token.Pos) []string {
	var out []string
	for _, call := range e.together[p] {
		if fn := e.callee(call); call.Lparen == p || fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "strings" || len(call.Args) != 2 {
			continue
		}
		if v := e.Info.Types[call.Args[1]].Value; v != nil && v.Kind() == constant.String {
			out = append(out, constant.StringVal(v))
		}
	}
	return out
}

func (e *errorFacts) inTest(p token.Pos) bool {
	s := e.files[e.Fset.File(p)]
	return p.IsValid() && (s == nil || s.test)
}

// pos is the place of the syntax that an instruction comes from.
func (e *errorFacts) pos(p token.Pos) facts.Pos {
	if !p.IsValid() || e.files[e.Fset.File(p)] == nil {
		return facts.Pos{File: -1}
	}
	if n, ok := e.calls[p]; ok {
		return e.span(n.Pos(), n.End())
	}
	if n, ok := e.compared[p]; ok {
		return e.span(n.Pos(), n.End())
	}
	if n, ok := e.returns[p]; ok {
		return e.span(n.Pos(), n.End())
	}
	return e.span(p, p+1)
}

// variables reads the initializers of package variables.
func (e *errorFacts) variables(init *ssa.Function) {
	for _, b := range init.Blocks {
		for _, instr := range b.Instrs {
			s, ok := instr.(*ssa.Store)
			if !ok {
				continue
			}
			g, ok := s.Addr.(*ssa.Global)
			if !ok || e.inTest(g.Pos()) {
				continue
			}
			if call, ok := s.Val.(*ssa.Call); ok && calledName(call.Common()) == "regexp.MustCompile" {
				e.patterns[g] = constText(call.Call.Args[0])
			}
			if symbol := e.symbol(g.Object()); symbol != "" && isError(s.Val.Type()) {
				if from := e.origins(s.Val); len(from) > 0 {
					e.out.Errors.Sentinels = append(e.out.Errors.Sentinels, facts.Sentinel{Var: e.key(symbol), From: from})
				}
			}
		}
	}
}

func (e *errorFacts) function(f *ssa.Function) {
	proc := e.procs.index[f]
	for _, b := range f.Blocks {
		for _, instr := range b.Instrs {
			switch instr := instr.(type) {
			case ssa.CallInstruction:
				e.arguments(instr)
				if call, ok := instr.(*ssa.Call); ok {
					e.asks(proc, call)
				}
			case *ssa.Return:
				for i, v := range instr.Results {
					if isError(v.Type()) {
						if !isNil(v) || !forNil(b) {
							e.out.Errors.Results = append(e.out.Errors.Results, e.result(proc, i, v, b))
						}
					}
				}
			case *ssa.BinOp:
				e.equal(proc, instr)
			case *ssa.TypeAssert:
				if isError(instr.X.Type()) && !types.IsInterface(instr.AssertedType) {
					e.ask(proc, "a type assertion", instr.Pos(), instr.X, e.errorType(instr.AssertedType))
				}
			}
		}
	}
	e.failures(f, proc)
	for _, inner := range f.AnonFuncs {
		e.function(inner)
	}
}

func (e *errorFacts) result(proc int32, i int, v ssa.Value, b *ssa.BasicBlock) facts.ErrorResult {
	from := e.origins(v)
	return facts.ErrorResult{Proc: proc, Index: int32(i), From: from, Not: e.excluded(b, from)}
}

// conditions gives the conditions under which a block runs, the nearest first, and which answer
// leads to it.
func conditions(b *ssa.BasicBlock) iter.Seq2[ssa.Value, bool] {
	return func(yield func(ssa.Value, bool) bool) {
		for d := b; d.Idom() != nil; d = d.Idom() {
			branch, ok := d.Idom().Instrs[len(d.Idom().Instrs)-1].(*ssa.If)
			if ok && len(d.Preds) == 1 && !yield(branch.Cond, d.Idom().Succs[0] == d) {
				return
			}
		}
	}
}

// forNil tells whether a block runs only when a parameter is nil.
func forNil(b *ssa.BasicBlock) bool {
	for cond, yes := range conditions(b) {
		cmp, ok := cond.(*ssa.BinOp)
		if !ok || !isNil(cmp.Y) {
			continue
		}
		if _, param := cmp.X.(*ssa.Parameter); param && (cmp.Op == token.EQL) == yes {
			return true
		}
	}
	return false
}

// arguments writes down which arguments of a call are errors or show them.
func (e *errorFacts) arguments(call ssa.CallInstruction) {
	site, ok := e.sites[call]
	if !ok {
		return
	}
	c := call.Common()
	stderr := slices.ContainsFunc(c.Args, isStderr)
	for i, arg := range c.Args {
		if index := argIndex(c, i); index >= 0 {
			var from []facts.Origin
			for _, err := range carried(arg, 0) {
				from = append(from, e.origins(err)...)
			}
			if known(from) {
				e.out.Errors.Args = append(e.out.Errors.Args, facts.ErrorArg{Site: site, Index: index, From: from, Stderr: stderr, Begun: begun(c),
					Known: e.expected(call.Block(), from)})
			}
		}
	}
}

// begun follows the receiver of a call through a chain of methods that return their receiver's
// type, to the call that has made it. It is "" for a receiver that does not come from a chain.
func begun(c *ssa.CallCommon) string {
	for {
		fn := c.StaticCallee()
		if fn == nil || fn.Signature.Recv() == nil {
			return ""
		}
		made, ok := c.Args[0].(*ssa.Call)
		if !ok {
			return ""
		}
		by := made.Call.StaticCallee()
		if by == nil {
			return ""
		}
		if recv := by.Signature.Recv(); recv == nil || !types.Identical(recv.Type(), fn.Signature.Recv().Type()) {
			return calledName(&made.Call)
		}
		c = &made.Call
	}
}

// expected tells whether a block runs only after a question about the error had the answer yes.
func (e *errorFacts) expected(b *ssa.BasicBlock, from []facts.Origin) bool {
	for cond, yes := range conditions(b) {
		if e.askedIn(cond, yes, from) {
			return true
		}
	}
	return false
}

// excluded names the variables and types that an error cannot be in a block, because a question
// for them had the answer no.
func (e *errorFacts) excluded(b *ssa.BasicBlock, from []facts.Origin) []string {
	var out []string
	for cond, yes := range conditions(b) {
		q := question{}
		switch asks := cond.(type) {
		case *ssa.Call:
			q = e.question(asks)
		case *ssa.Extract:
			if is, ok := asks.Tuple.(*ssa.TypeAssert); ok {
				q = question{err: is.X, targets: e.errorType(is.AssertedType)}
			}
		case *ssa.BinOp:
			if isError(asks.X.Type()) && isError(asks.Y.Type()) && !isNil(asks.Y) {
				q = question{err: asks.X, targets: named(e.origins(asks.Y)), unequal: asks.Op == token.NEQ}
			}
		}
		if q.err != nil && q.unequal == yes && e.about(q.err, from) {
			for _, o := range q.targets {
				out = append(out, o.Name)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// about tells whether a value is one of the errors.
func (e *errorFacts) about(v ssa.Value, from []facts.Origin) bool {
	return isError(v.Type()) && slices.ContainsFunc(e.origins(v), func(o facts.Origin) bool {
		return o.Kind != facts.NilError && slices.ContainsFunc(from, o.Same)
	})
}

func (e *errorFacts) askedIn(cond ssa.Value, yes bool, from []facts.Origin) bool {
	about := func(v ssa.Value) bool { return e.about(v, from) }
	switch cond := cond.(type) {
	case *ssa.UnOp:
		return cond.Op == token.NOT && e.askedIn(cond.X, !yes, from)
	case *ssa.Call:
		return yes && slices.ContainsFunc(cond.Call.Args, about)
	case *ssa.Extract:
		is, ok := cond.Tuple.(*ssa.TypeAssert)
		return ok && yes && about(is.X)
	case *ssa.BinOp:
		return !isNil(cond.Y) && (cond.Op == token.EQL && yes || cond.Op == token.NEQ && !yes) && about(cond.X)
	}
	return false
}

// isStderr: os.Stderr, or what a command line library calls so.
func isStderr(v ssa.Value) bool {
	switch v := v.(type) {
	case *ssa.MakeInterface:
		return isStderr(v.X)
	case *ssa.UnOp:
		g, ok := v.X.(*ssa.Global)
		return ok && globalName(g) == "os.Stderr"
	case *ssa.Call:
		return calledName(v.Common()) == "(*github.com/spf13/cobra.Command).ErrOrStderr"
	}
	return false
}

// carried finds the errors in an argument: the argument itself, its text, a list that holds
// it, or what a function outside the project made of it, as in zap.Error(err).
func carried(v ssa.Value, depth int) []ssa.Value {
	const deepest = 6
	if depth > deepest {
		return nil
	}
	if shown := shownErrors(v); len(shown) > 0 {
		return shown
	}
	var out []ssa.Value
	switch v := v.(type) {
	case *ssa.MakeInterface:
		return carried(v.X, depth+1)
	case *ssa.Slice:
		for _, el := range elements(v) {
			out = append(out, carried(el, depth+1)...)
		}
	case *ssa.Call:
		if basic, ok := v.Type().Underlying().(*types.Basic); ok && basic.Info()&types.IsString == 0 {
			return nil // a question about the error
		}
		for _, arg := range v.Call.Args {
			out = append(out, carried(arg, depth+1)...)
		}
	}
	return out
}

// question asks for errors: by a function, or with != instead of ==.
type question struct {
	by      string
	err     ssa.Value
	targets []facts.Origin
	unequal bool
}

// question reads errors.Is, errors.As and os.IsNotExist with its kind. The result is empty for other calls.
func (e *errorFacts) question(call *ssa.Call) question {
	args := call.Call.Args
	switch calledName(call.Common()) {
	case "errors.Is", "golang.org/x/xerrors.Is", "github.com/pkg/errors.Is", "github.com/cockroachdb/errors.Is":
		return question{by: "errors.Is", err: args[0], targets: named(e.origins(args[1]))}
	case "errors.As", "golang.org/x/xerrors.As", "github.com/pkg/errors.As", "github.com/cockroachdb/errors.As":
		target := args[1]
		if mk, ok := target.(*ssa.MakeInterface); ok {
			target = mk.X
		}
		if p, ok := target.Type().Underlying().(*types.Pointer); ok {
			return question{by: "errors.As", err: args[0], targets: e.errorType(p.Elem())}
		}
	case "errors.AsType":
		if t := call.Call.StaticCallee().TypeArgs(); len(t) == 1 {
			return question{by: "errors.AsType", err: args[0], targets: e.errorType(t[0])}
		}
	case "os.IsNotExist", "os.IsExist", "os.IsPermission":
		if inner, ok := args[0].(*ssa.Call); ok && slices.ContainsFunc(inner.Call.Args, func(v ssa.Value) bool { return isError(v.Type()) }) {
			break // `os.IsNotExist(rootCause(err))` has taken the error out
		}
		name := calledName(call.Common())
		return question{by: name, err: args[0], targets: []facts.Origin{{Kind: facts.Variable, Name: "io/fs.Err" + strings.TrimPrefix(name, "os.Is")}}}
	}
	return question{}
}

// asks finds errors.Is, errors.As and searches in the text of an error.
func (e *errorFacts) asks(proc int32, call *ssa.Call) {
	if q := e.question(call); q.err != nil {
		e.ask(proc, q.by, call.Pos(), q.err, q.targets)
		return
	}
	name := calledName(call.Common())
	args := call.Call.Args
	switch name {
	case "strings.Contains", "strings.HasPrefix", "strings.HasSuffix", "strings.EqualFold", "strings.Index":
		e.matched(proc, call, name, args[0], constText(args[1]), name == "strings.EqualFold", "")
	case "regexp.MatchString":
		e.matched(proc, call, name, args[1], constText(args[0]), false, "")
	case "(*regexp.Regexp).MatchString", "(*regexp.Regexp).FindString", "(*regexp.Regexp).FindStringSubmatch":
		text, remark := e.pattern(args[0])
		e.matched(proc, call, name, args[1], text, false, remark)
	}
}

// unwraps tells whether a function goes through the layers of an error itself.
func unwraps(fn *ssa.Function) bool {
	if fn == nil {
		return false
	}
	return slices.ContainsFunc(fn.Blocks, func(b *ssa.BasicBlock) bool {
		return slices.ContainsFunc(b.Instrs, func(at ssa.Instruction) bool {
			call, ok := at.(ssa.CallInstruction)
			if !ok {
				return false
			}
			if c := call.Common(); c.IsInvoke() {
				return c.Method.Name() == "Unwrap"
			}
			return calledName(call.Common()) == "errors.Unwrap"
		})
	})
}

// handedOn: in `err == io.EOF || isClosed(err)` another function of the project tells the same error apart.
func (e *errorFacts) handedOn(err ssa.Value) bool {
	refs := err.Referrers()
	return refs != nil && slices.ContainsFunc(*refs, func(at ssa.Instruction) bool {
		call, ok := at.(*ssa.Call)
		if !ok || call.Call.StaticCallee() == nil || call.Call.StaticCallee().Pkg == nil || !e.Own(call.Call.StaticCallee().Pkg.Pkg) {
			return false
		}
		t, ok := call.Type().Underlying().(*types.Basic)
		return ok && t.Kind() == types.Bool
	})
}

func (e *errorFacts) ask(proc int32, by string, pos token.Pos, err ssa.Value, targets []facts.Origin) {
	if len(targets) == 0 {
		return
	}
	if of := e.origins(err); known(of) {
		e.out.Errors.Asks = append(e.out.Errors.Asks, facts.ErrorAsk{Proc: proc, Pos: e.pos(pos), By: by, Of: of, For: targets, Deeper: unwraps(err.Parent()) || e.handedOn(err)})
	}
}

// named keeps the origins that have a name to ask for.
func named(from []facts.Origin) []facts.Origin {
	return slices.DeleteFunc(from, func(o facts.Origin) bool { return o.Kind != facts.Variable })
}

func (e *errorFacts) errorType(t types.Type) []facts.Origin {
	n := namedOf(t)
	if n == nil || types.IsInterface(n) {
		return nil
	}
	return []facts.Origin{{Kind: facts.Typed, Name: typeName(n)}}
}

// equal: err == ErrX, a case of `switch err`, and err.Error() == "text".
func (e *errorFacts) equal(proc int32, op *ssa.BinOp) {
	if op.Op != token.EQL && op.Op != token.NEQ {
		return
	}
	x, y := op.X, op.Y
	if _, ok := x.(*ssa.Const); ok {
		x, y = y, x
	}
	if text := constText(y); text != "" {
		e.matched(proc, op, "==", x, text, false, "")
		return
	}
	if !isError(x.Type()) || !isError(y.Type()) {
		return
	}
	if len(named(e.origins(y))) == 0 {
		x, y = y, x
	}
	e.ask(proc, "==", op.Pos(), x, named(e.origins(y)))
}

// matched: code that looks for a constant in the text of an error. remark is the comment of the
// variable that holds the pattern.
func (e *errorFacts) matched(proc int32, at ssa.Instruction, by string, v ssa.Value, text string, fold bool, remark string) {
	for {
		call, ok := v.(*ssa.Call)
		if !ok {
			break
		}
		name := calledName(call.Common())
		if name != "strings.ToLower" && name != "strings.ToUpper" && name != "strings.TrimSpace" {
			break
		}
		fold = fold || name != "strings.TrimSpace"
		v = call.Call.Args[0]
	}
	if text == "" {
		return
	}
	var of []facts.Origin
	if received(v) && strings.Contains(text, " ") {
		of = append(of, facts.Origin{Kind: facts.Received})
	}
	for _, err := range shownErrors(v) {
		of = append(of, e.origins(err)...)
	}
	if !known(of) {
		return
	}
	pos := at.Pos()
	ask := facts.ErrorAsk{Proc: proc, Pos: e.pos(pos), By: by, Of: of, Text: text, Fold: fold, With: e.alsoSearched(pos), Not: e.excluded(at.Block(), of)}
	var operands []ast.Expr
	if call := e.calls[pos]; call != nil {
		operands = call.Args
	} else if cmp := e.compared[pos]; cmp != nil {
		operands = []ast.Expr{cmp.X, cmp.Y}
	}
	for _, x := range operands {
		if name := e.constant(x); name != "" {
			ask.Const = name
		}
	}
	// The text may be made on a line above: `text := err.Error()`.
	for _, said := range []string{remark, declOf(at.Parent()).Doc.Text(), e.saidAt(pos), e.saidAt(v.Pos())} {
		ask.Explained = ask.Explained || aboutTexts.MatchString(said) || strings.Contains(strings.ToLower(said), strings.ToLower(text))
	}
	e.out.Errors.Asks = append(e.out.Errors.Asks, ask)
}

// aboutTexts: whoever writes about the message of an error has decided to look at it.
var aboutTexts = regexp.MustCompile(`(?i)\b(wording|messages?|phras\w*|prose|substrings?)\b`)

// saidAt gives the comments above and beside a line.
func (e *errorFacts) saidAt(at token.Pos) string {
	s := e.files[e.Fset.File(at)]
	if !at.IsValid() || s == nil {
		return ""
	}
	if s.said == nil {
		s.said = map[int]string{}
		for _, g := range s.ast.Comments {
			s.said[s.line(g.Pos())] += g.Text()
			if s.alone(g) {
				s.said[s.line(g.End())+1] += g.Text()
			}
		}
	}
	return s.said[s.line(at)]
}

// received tells whether a string comes from a field with a tag, as messages between processes
// have them.
func received(v ssa.Value) bool {
	if mk, ok := v.(*ssa.MakeInterface); ok {
		v = mk.X
	}
	if !isString(v.Type()) {
		return false
	}
	if load, ok := v.(*ssa.UnOp); ok {
		v = load.X
	}
	of, field := types.Type(nil), 0
	switch v := v.(type) {
	case *ssa.Field:
		of, field = v.X.Type(), v.Field
	case *ssa.FieldAddr:
		of, field = v.X.Type(), v.Field
	}
	st, ok := structOf(of)
	return ok && st.Tag(field) != ""
}

// constant is the full name of the constant that an expression names, "" for others.
func (e *errorFacts) constant(x ast.Expr) string {
	x = ast.Unparen(x)
	if sel, ok := x.(*ast.SelectorExpr); ok {
		x = sel.Sel
	}
	id, ok := x.(*ast.Ident)
	if !ok {
		return ""
	}
	c, ok := e.Info.Uses[id].(*types.Const)
	if !ok || c.Pkg() == nil {
		return ""
	}
	return c.Pkg().Path() + "." + c.Name()
}

// constText is a constant string, else "".
func constText(v ssa.Value) string {
	if _, ok := v.(*ssa.Const); !ok || !isString(v.Type()) {
		return ""
	}
	return textOf(v)
}

func isString(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

// pattern is the constant that a regular expression was compiled from, with the comment of the
// variable that holds it.
func (e *errorFacts) pattern(re ssa.Value) (text, remark string) {
	switch re := re.(type) {
	case *ssa.Call:
		if calledName(re.Common()) == "regexp.MustCompile" {
			return constText(re.Call.Args[0]), ""
		}
	case *ssa.UnOp:
		if g, ok := re.X.(*ssa.Global); ok {
			return e.patterns[g], e.remarks[g.Object()]
		}
	}
	return "", ""
}

// erasure gives a call that keeps only the text of an error its place in the facts.
func (e *errorFacts) erasure(call *ssa.Call, erased facts.Erasure) int32 {
	i, ok := e.erasures[call]
	if !ok {
		erased.Pos = e.pos(call.Pos())
		e.out.Errors.Erasures = append(e.out.Errors.Erasures, erased)
		i = int32(len(e.out.Errors.Erasures))
		e.erasures[call] = i
	}
	return i
}

// commented tells whether a comment stands above, in or beside the syntax.
func (e *errorFacts) commented(first, last ast.Node) bool {
	s := e.files[e.Fset.File(first.Pos())]
	return s != nil && s.explained(first, last)
}
