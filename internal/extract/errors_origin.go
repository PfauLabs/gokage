package extract

import (
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/tools/go/ssa"

	"github.com/PfauLabs/gokage/internal/facts"
)

// originWalk collects the origins of one value.
type originWalk struct {
	*errorFacts
	seen map[originStep]bool
	out  []facts.Origin
}

type originStep struct {
	v       ssa.Value
	wrapped bool
	erased  int32
}

// origins finds out where an error value may come from, within one function and the literals
// that share variables with it.
func (e *errorFacts) origins(v ssa.Value) []facts.Origin {
	w := originWalk{errorFacts: e, seen: map[originStep]bool{}}
	w.walk(originStep{v: v})
	return w.out
}

// known tells whether something can be said about one of the origins.
func known(from []facts.Origin) bool {
	return slices.ContainsFunc(from, func(o facts.Origin) bool { return o.Kind != facts.Unknown })
}

func (w *originWalk) add(at originStep, o facts.Origin, pos token.Pos) {
	o.Wrapped, o.Erased = at.wrapped, at.erased
	place := w.pos(pos)
	o.File, o.Line, o.Column = place.File, place.Line, place.Column
	if !slices.Contains(w.out, o) {
		w.out = append(w.out, o)
	}
}

func (w *originWalk) walk(at originStep) {
	if at.v == nil || w.seen[at] {
		return
	}
	w.seen[at] = true
	to := func(vs ...ssa.Value) {
		for _, v := range vs {
			w.walk(originStep{v, at.wrapped, at.erased})
		}
	}
	switch v := at.v.(type) {
	case *ssa.Const:
		if v.IsNil() {
			w.add(at, facts.Origin{Kind: facts.NilError}, token.NoPos)
		} else {
			w.typed(at, v, v.Pos()) // MyErr("text")
		}
	case *ssa.MakeInterface:
		to(v.X)
	case *ssa.ChangeInterface:
		to(v.X)
	case *ssa.ChangeType:
		to(v.X)
	case *ssa.TypeAssert:
		to(v.X)
	case *ssa.Phi:
		to(v.Edges...)
	case *ssa.Parameter:
		if i := paramIndex(v); i >= 0 {
			w.add(at, facts.Origin{Kind: facts.Given, Index: i}, v.Pos())
		} else {
			w.unknown(at)
		}
	case *ssa.Extract:
		switch tuple := v.Tuple.(type) {
		case *ssa.TypeAssert:
			to(tuple.X)
		case *ssa.Call:
			w.returned(at, tuple, v.Index)
		default:
			w.unknown(at)
		}
	case *ssa.Call:
		if !w.made(at, v) {
			w.returned(at, v, 0)
		}
	case *ssa.Alloc:
		w.typed(at, v, v.Pos())
	case *ssa.UnOp:
		if v.Op != token.MUL {
			w.unknown(at)
			return
		}
		if g, ok := v.X.(*ssa.Global); ok {
			w.add(at, facts.Origin{Kind: facts.Variable, Name: globalName(g)}, v.Pos())
			return
		}
		stored, all := w.reaching(v)
		if local, ok := v.X.(*ssa.Alloc); ok && len(stored) == 0 && !types.IsInterface(v.Type()) && !isPointer(v.Type()) {
			w.typed(at, local, local.Pos()) // MyErr{...}
			return
		}
		if !all {
			w.unknown(at)
		}
		to(stored...)
	case *ssa.Convert:
		w.typed(at, v, v.Pos())
	default:
		w.unknown(at)
	}
}

func (w *originWalk) unknown(at originStep) {
	w.add(at, facts.Origin{Kind: facts.Unknown}, token.NoPos)
}

func isPointer(t types.Type) bool {
	_, ok := t.Underlying().(*types.Pointer)
	return ok
}

func globalName(g *ssa.Global) string { return g.Pkg.Pkg.Path() + "." + g.Name() }

// paramIndex counts parameters without the receiver, which gives -1.
func paramIndex(v *ssa.Parameter) int32 {
	i := slices.Index(v.Parent().Params, v)
	if v.Parent().Signature.Recv() != nil {
		i--
	}
	return int32(i)
}

// argIndex does the same for the arguments of a call.
func argIndex(c *ssa.CallCommon, i int) int32 {
	if !c.IsInvoke() && c.Signature().Recv() != nil {
		i--
	}
	return int32(i)
}

func (w *originWalk) returned(at originStep, call *ssa.Call, result int) {
	if site, ok := w.sites[call]; ok {
		w.add(at, facts.Origin{Kind: facts.Returned, Index: site, Result: int32(result)}, call.Pos())
	} else {
		w.unknown(at)
	}
}

// typed is a value of an error type that is made here. The errors in its fields can be found
// through it when the type has an Unwrap method.
func (w *originWalk) typed(at originStep, v ssa.Value, pos token.Pos) {
	t := v.Type()
	if a, ok := v.(*ssa.Alloc); ok {
		t = a.Type().Underlying().(*types.Pointer).Elem()
	}
	named := namedOf(t)
	if named == nil || !isError(named) && !isError(types.NewPointer(named)) {
		w.unknown(at)
		return
	}
	w.add(at, facts.Origin{Kind: facts.Typed, Name: typeName(named)}, pos)
	a, ok := v.(*ssa.Alloc)
	if !ok {
		return
	}
	if m, _, _ := types.LookupFieldOrMethod(types.NewPointer(t), true, named.Obj().Pkg(), "Unwrap"); m == nil {
		return
	}
	for _, r := range *a.Referrers() {
		field, ok := r.(*ssa.FieldAddr)
		if !ok {
			continue
		}
		for _, r := range *field.Referrers() {
			if s, ok := r.(*ssa.Store); ok && s.Addr == field && isError(s.Val.Type()) {
				w.walk(originStep{v: s.Val, wrapped: true, erased: at.erased})
			}
		}
	}
}

func typeName(named *types.Named) string {
	if named.Obj().Pkg() == nil {
		return named.Obj().Name()
	}
	return named.Obj().Pkg().Path() + "." + named.Obj().Name()
}

// made handles the calls that make an error from text or from other errors.
func (w *originWalk) made(at originStep, call *ssa.Call) bool {
	name := calledName(call.Common())
	args := call.Call.Args
	switch name {
	case "errors.New", "github.com/pkg/errors.New", "golang.org/x/xerrors.New":
		w.add(at, facts.Origin{Kind: facts.Message, Text: textOf(args[0]), Const: w.firstArg(call)}, call.Pos())
		w.erase(at, call, args[0], facts.Erasure{How: displayName(name) + " with its text"})
		if received(args[0]) {
			w.add(at, facts.Origin{Kind: facts.Received}, call.Pos())
		}
	case "fmt.Errorf", "github.com/pkg/errors.Errorf", "golang.org/x/xerrors.Errorf":
		format := textOf(args[0])
		w.add(at, facts.Origin{Kind: facts.Message, Text: format, Const: w.firstArg(call)}, call.Pos())
		verbs, chosen := verbsOf(format), strings.Contains(format, "%w")
		for i, arg := range elements(args[1]) {
			switch verb := verbs[i]; verb {
			case 'w':
				w.walk(originStep{v: arg, wrapped: true, erased: at.erased})
			case 'v', 's', 'q':
				w.erase(at, call, arg, facts.Erasure{How: displayName(name) + " with %" + string(verb), Chosen: chosen})
				if received(arg) && !worded.MatchString(format) {
					w.add(at, facts.Origin{Kind: facts.Received}, call.Pos())
				}
			}
		}
	case "errors.Join":
		for _, arg := range elements(args[0]) {
			w.walk(originStep{v: arg, wrapped: true, erased: at.erased})
		}
	default:
		return false
	}
	return true
}

// worded finds a word of its own in a format. Without one, as in "%s", the message is an argument.
var worded = regexp.MustCompile(`(^|[^%\w.])\w{2,}`)

// firstArg names the constant that a call gets first.
func (w *originWalk) firstArg(call *ssa.Call) string {
	if n := w.calls[call.Pos()]; n != nil && len(n.Args) > 0 {
		return w.constant(n.Args[0])
	}
	return ""
}

// displayName drops the directories of a package path.
func displayName(name string) string { return name[strings.LastIndexByte(name, '/')+1:] }

// erase goes on with the errors whose text is in v.
func (w *originWalk) erase(at originStep, call *ssa.Call, v ssa.Value, how facts.Erasure) {
	shown := shownErrors(v)
	if len(shown) == 0 {
		return
	}
	if at.erased == 0 {
		at.erased = w.erasure(call, how)
	}
	for _, err := range shown {
		w.walk(originStep{v: err, erased: at.erased})
	}
}

// shownErrors finds the errors whose text goes into a string or an argument of fmt: err,
// err.Error(), fmt.Sprintf("%v", err), "x: " + err.Error().
func shownErrors(v ssa.Value) []ssa.Value {
	if isError(v.Type()) {
		return []ssa.Value{v}
	}
	switch v := v.(type) {
	case *ssa.MakeInterface:
		return shownErrors(v.X)
	case *ssa.ChangeInterface:
		return shownErrors(v.X)
	case *ssa.BinOp:
		if v.Op == token.ADD {
			return append(shownErrors(v.X), shownErrors(v.Y)...)
		}
	case *ssa.Call:
		if err := textedError(v); err != nil {
			return []ssa.Value{err}
		}
		var out []ssa.Value
		switch calledName(v.Common()) {
		case "fmt.Sprintf":
			verbs := verbsOf(textOf(v.Call.Args[0]))
			for i, arg := range elements(v.Call.Args[1]) {
				if verb := verbs[i]; verb == 'v' || verb == 's' || verb == 'q' {
					out = append(out, shownErrors(arg)...)
				}
			}
		case "fmt.Sprint", "fmt.Sprintln":
			for _, arg := range elements(v.Call.Args[0]) {
				out = append(out, shownErrors(arg)...)
			}
		}
		return out
	}
	return nil
}

// textedError gives the err of err.Error().
func textedError(call *ssa.Call) ssa.Value {
	c := call.Common()
	if c.IsInvoke() {
		if c.Method.Name() == "Error" && isError(c.Value.Type()) {
			return c.Value
		}
		return nil
	}
	if f := c.StaticCallee(); f != nil && f.Name() == "Error" && len(c.Args) == 1 && isError(c.Args[0].Type()) {
		return c.Args[0]
	}
	return nil
}

// textOf is a constant string, with a verb for every part that is not known.
func textOf(v ssa.Value) string {
	switch v := v.(type) {
	case *ssa.Const:
		if v.Value != nil && v.Value.Kind() == constant.String {
			return constant.StringVal(v.Value)
		}
	case *ssa.BinOp:
		if v.Op == token.ADD {
			return textOf(v.X) + textOf(v.Y)
		}
	case *ssa.Call:
		if calledName(v.Common()) == "fmt.Sprintf" {
			return textOf(v.Call.Args[0])
		}
	}
	return "%v"
}

// verbsOf gives the verb that formats each argument.
func verbsOf(format string) map[int]rune {
	out := map[int]rune{}
	arg := 0
	for {
		_, rest, ok := strings.Cut(format, "%")
		if !ok {
			return out
		}
		format = rest
		for format != "" {
			r, size := utf8.DecodeRuneInString(format)
			if r == '[' {
				if inside, after, ok := strings.Cut(format[1:], "]"); ok {
					if n, err := strconv.Atoi(inside); err == nil {
						arg, format = n-1, after
						continue
					}
				}
			}
			format = format[size:]
			if strings.ContainsRune("+-# 0123456789.", r) {
				continue
			}
			if r == '*' {
				arg++ // a width takes an argument
				continue
			}
			if r != '%' {
				out[arg] = r
				arg++
			}
			break
		}
	}
}

// elements gives the values of a slice that is written in place, such as variadic arguments.
func elements(v ssa.Value) []ssa.Value {
	slice, ok := v.(*ssa.Slice)
	if !ok {
		return nil
	}
	array, ok := slice.X.(*ssa.Alloc)
	if !ok {
		return nil
	}
	pointer, ok := array.Type().Underlying().(*types.Pointer)
	if !ok {
		return nil
	}
	of, ok := pointer.Elem().Underlying().(*types.Array)
	if !ok {
		return nil
	}
	out := make([]ssa.Value, of.Len())
	for _, r := range *array.Referrers() {
		at, ok := r.(*ssa.IndexAddr)
		if !ok {
			continue
		}
		i, ok := at.Index.(*ssa.Const)
		if !ok {
			continue
		}
		for _, r := range *at.Referrers() {
			if s, ok := r.(*ssa.Store); ok && s.Addr == at {
				out[i.Int64()] = s.Val
			}
		}
	}
	return slices.DeleteFunc(out, func(v ssa.Value) bool { return v == nil })
}

// reaching finds the values that a load of a local variable may see: the last stores on the
// ways to it. When a way has none, the value may come from the function around a literal, or
// from a literal. all is false when the load may see something else.
func (e *errorFacts) reaching(load *ssa.UnOp) (out []ssa.Value, all bool) {
	local, isLocal := load.X.(*ssa.Alloc)
	if _, free := load.X.(*ssa.FreeVar); !isLocal && !free {
		return nil, false
	}
	open := false // some way has no store
	seen := map[*ssa.BasicBlock]bool{}
	var back func(b *ssa.BasicBlock, before int)
	back = func(b *ssa.BasicBlock, before int) {
		for i := before - 1; i >= 0; i-- {
			if s, ok := b.Instrs[i].(*ssa.Store); ok && s.Addr == load.X {
				out = append(out, s.Val)
				return
			}
		}
		open = open || len(b.Preds) == 0
		for _, p := range b.Preds {
			if !seen[p] {
				seen[p] = true
				back(p, len(p.Instrs))
			}
		}
	}
	back(load.Block(), slices.Index(load.Block().Instrs, ssa.Instruction(load)))
	if !isLocal {
		if open {
			out = append(out, storesTo(load.X, e.bound)...)
		}
		return out, !open || len(out) > 0
	}
	all = !open
	for _, r := range *local.Referrers() {
		switch r := r.(type) {
		case ssa.CallInstruction:
			all = false // it gets the address
		case *ssa.MakeClosure:
			for i, bound := range r.Bindings {
				stored := storedIn(r.Fn.(*ssa.Function).FreeVars[i])
				if bound != local || len(stored) == 0 {
					continue
				}
				all = false
				if open {
					out = append(out, stored...)
				}
			}
		}
	}
	return out, all
}

// storedIn finds what a literal stores in a variable that it shares.
func storedIn(v *ssa.FreeVar) []ssa.Value {
	var out []ssa.Value
	for _, r := range *v.Referrers() {
		if s, ok := r.(*ssa.Store); ok && s.Addr == v {
			out = append(out, s.Val)
		}
	}
	return out
}
