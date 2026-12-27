package extract

import (
	"go/ast"
	"go/constant"
	"go/types"
	"regexp"
	"strconv"
	"strings"
)

// named pairs values with the names beside them in the text of a call: `Info("up", "host", port, "port", host)`,
// `Printf("host=%s port=%s", port, host)` and `Info("up", zap.String("host", port), zap.String("port", host))`.
func (r *swapReader) named(callee *types.Func, call *ast.CallExpr) []target {
	var out []target
	add := func(name string, value ast.Expr) {
		if keyWord.MatchString(name) {
			out = append(out, target{name: name[strings.LastIndexByte(name, '.')+1:], typ: r.b.Info.TypeOf(value), value: value})
		}
	}
	for _, arg := range call.Args {
		if field, ok := ast.Unparen(arg).(*ast.CallExpr); ok && len(field.Args) == 2 {
			if name, ok := r.text(field.Args[0]); ok {
				add(name, field.Args[1])
			}
		}
	}
	sig := callee.Signature()
	start := sig.Params().Len() - 1
	if !sig.Variadic() || call.Ellipsis.IsValid() || len(call.Args) <= start || !isAny(sig.Params().At(start).Type().(*types.Slice).Elem()) {
		return out
	}
	if start > 0 {
		if format, ok := r.text(call.Args[start-1]); ok && strings.Contains(format, "%") {
			verbs := verb.FindAllStringSubmatchIndex(strings.ReplaceAll(format, "%%", "  "), -1)
			if len(verbs) == len(call.Args)-start {
				for i, v := range verbs {
					if v[2] >= 0 {
						add(format[v[2]:v[3]], call.Args[start+i])
					}
				}
			}
			return out
		}
	}
	for i := start; i+1 < len(call.Args); i++ {
		if name, ok := r.text(call.Args[i]); ok {
			add(strings.TrimRight(name, ":= "), call.Args[i+1])
			i++
		}
	}
	return out
}

var (
	keyWord = regexp.MustCompile(`^[A-Za-z][\w.-]*$`)
	// verb finds `%s` and the word before it, as in `port=%s`, `port: %q` and `port '%s'`.
	verb = regexp.MustCompile("(?:([A-Za-z][\\w-]*)[ \t]*[:=]?[ \t]*[\"'`(\\[<]?)?%[-+# 0]*[0-9]*(?:\\.[0-9]+)?[a-zA-Z]")
)

// columns pairs values with the columns of a query: `Exec("INSERT INTO t (a, b) VALUES (?, ?)", b, a)`, and
// `QueryRow("SELECT a, b FROM t").Scan(&b, &a)`.
func (r *swapReader) columns(callee *types.Func, call *ast.CallExpr) []target {
	// A function that takes the values one by one may put them in an order of its own.
	if !callee.Signature().Variadic() || call.Ellipsis.IsValid() {
		return nil
	}
	var names []string
	values := call.Args
	if callee.Name() == "Scan" {
		sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if !ok {
			return nil
		}
		asked, ok := ast.Unparen(sel.X).(*ast.CallExpr)
		if !ok {
			asked = r.once(sel.X)
		}
		if asked != nil {
			if query, _ := r.query(asked); query != "" {
				names = selected(query)
			}
		}
	} else if query, at := r.query(call); query != "" && at+1 >= callee.Signature().Params().Len()-1 {
		names, values = placeholders(query), call.Args[at+1:]
	}
	if len(names) != len(values) {
		return nil
	}
	out := make([]target, len(names))
	for i, name := range names {
		out[i] = target{name: name, typ: r.b.Info.TypeOf(values[i]), value: values[i]}
	}
	return out
}

// once gives the call that a variable gets its only value from.
func (r *swapReader) once(x ast.Expr) *ast.CallExpr {
	call, _ := r.onlyValue(x).(*ast.CallExpr)
	return call
}

// onlyValue is what the function assigns to a local variable, nil if it does so more than once.
func (r *swapReader) onlyValue(x ast.Expr) ast.Expr {
	id, ok := ast.Unparen(x).(*ast.Ident)
	if !ok {
		return nil
	}
	v, ok := r.b.Info.Uses[id].(*types.Var)
	if !ok {
		return nil
	}
	if r.assigned == nil {
		r.assigned = map[types.Object][]ast.Expr{}
		ast.Inspect(r.fn.Body, func(n ast.Node) bool {
			if a, ok := n.(*ast.AssignStmt); ok {
				for i, left := range a.Lhs {
					if id, ok := left.(*ast.Ident); ok {
						to := r.b.Info.ObjectOf(id)
						r.assigned[to] = append(r.assigned[to], ast.Unparen(a.Rhs[min(i, len(a.Rhs)-1)]))
					}
				}
			}
			return true
		})
	}
	if values := r.assigned[v]; len(values) == 1 {
		return values[0]
	}
	return nil
}

// text gives a constant text, also by way of a variable.
func (r *swapReader) text(x ast.Expr) (string, bool) {
	v := r.b.Info.Types[x].Value
	if v == nil {
		if made := r.onlyValue(x); made != nil {
			v = r.b.Info.Types[made].Value
		}
	}
	if v == nil || v.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(v), true
}

// query finds the argument with the text of a query.
func (r *swapReader) query(call *ast.CallExpr) (text string, at int) {
	for i, arg := range call.Args[:min(len(call.Args), 3)] {
		if text, ok := r.text(arg); ok && isQuery.MatchString(text) {
			return text, i
		}
	}
	return "", 0
}

var (
	isQuery     = regexp.MustCompile(`(?i)^\s*(select|insert|replace|update|delete)\s`)
	columnList  = regexp.MustCompile(`(?is)^\s*select\s+(?:distinct\s+)?(.*?)\sfrom\s|\sreturning\s+(.*?)\s*;?\s*$`)
	columnName  = regexp.MustCompile("^[^()]*?[\"`\\[]?([A-Za-z_]\\w*)[\"`\\]]?$|(?is)^.*\\sas\\s+[\"`\\[]?([A-Za-z_]\\w*)[\"`\\]]?$")
	inserted    = regexp.MustCompile(`(?is)^\s*(?:insert|replace)\s[^(]*\(([^()]*)\)\s*values\s*\(`)
	placeholder = regexp.MustCompile(`\?|\$([0-9]+)`)
	compared    = regexp.MustCompile("([A-Za-z_]\\w*)[\"`\\]]?\\s*(?:=|<>|!=|<=|>=|<|>|(?i:\\slike|\\silike))\\s*$")
)

// selected gives the names of the columns that a query returns, "" for one without a name.
func selected(query string) []string {
	m := columnList.FindStringSubmatch(query)
	if m == nil {
		return nil
	}
	var out []string
	for _, column := range splitList(m[1] + m[2]) {
		name := columnName.FindStringSubmatch(strings.TrimSpace(column))
		if name == nil {
			out = append(out, "")
			continue
		}
		out = append(out, name[1]+name[2])
	}
	return out
}

// placeholders gives the column for each value that a query gets, "" for one that has none.
func placeholders(query string) []string {
	names := map[int]string{}
	last, next := 0, 0
	values := inserted.FindStringSubmatchIndex(query)
	var columns, given []string
	start, end := 0, 0
	if values != nil {
		columns = splitList(query[values[2]:values[3]])
		start = values[1]
		given = splitList(untilClosed(query[start:]))
		end = start + len(untilClosed(query[start:]))
	}
	for _, p := range placeholder.FindAllStringSubmatchIndex(query, -1) {
		i := next
		if p[2] >= 0 {
			i, _ = strconv.Atoi(query[p[2]:p[3]])
			i--
		}
		next++
		last = max(last, i+1)
		name := ""
		if values != nil && p[0] >= start && p[0] < end {
			at := len(splitList(query[start:p[0]]+"x")) - 1
			if len(columns) == len(given) && strings.TrimSpace(given[at]) == query[p[0]:p[1]] {
				name = strings.Trim(strings.TrimSpace(columns[at]), "\"`[]")
			}
		} else if m := compared.FindStringSubmatch(query[:p[0]]); m != nil {
			name = m[1]
		}
		if names[i] == "" {
			names[i] = name
		}
	}
	out := make([]string, last)
	for i := range out {
		out[i] = names[i]
	}
	return out
}

// splitList splits at the commas outside of parentheses.
func splitList(text string) []string {
	var out []string
	depth, start := 0, 0
	for i, c := range text {
		switch {
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == ',' && depth == 0:
			out = append(out, text[start:i])
			start = i + 1
		}
	}
	return append(out, text[start:])
}

// untilClosed gives the text up to the parenthesis that closes what was open before it.
func untilClosed(text string) string {
	depth := 1
	for i, c := range text {
		switch c {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return text[:i]
			}
		}
	}
	return text
}
