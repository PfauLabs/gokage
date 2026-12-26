package extract

import (
	"go/ast"
	"go/token"
	"regexp"
	"strconv"
	"strings"
)

var (
	// worked finds texts that tell somebody that something has been done, and butNot those that say the
	// contrary, or say it of something else.
	worked = regexp.MustCompile(`(?i)\b(saved|stored|created|updated|deleted|removed|cleared|added|written|wrote|sent|success\w*|completed?|registered|unregistered|enabled|disabled|` +
		`applied|restored|reset|renamed|moved|exported|imported|published|revoked|granted|injected|uploaded|committed|recorded|paired|unpaired|linked|unlinked|scheduled|changed|marked|done)\b`)
	butNot = regexp.MustCompile(`(?i)\b(not|no|nothing|never|fail\w*|errors?|unable|could|cannot|can't|if|when|will|would|already|unless|skip\w*|try|trying)\b`)
	// speaks finds functions that tell somebody something. Nobody relies on a debug log.
	speaks  = regexp.MustCompile(`(?i)print|info|log|success|notice|json|write|send|reply|respond|response|render|flash|broadcast|say|note|output|msg|message|^ok$|^done$|toast`)
	whisper = regexp.MustCompile(`(?i)debug|trace|verbose|err|fail|warn`)
)

// announced gives the text or the answer with which the code reports success right after a statement:
// up to three statements further on, or behind the branch that the statement is in.
func (b *builder) announced(stack []ast.Node, n ast.Node) (text string, at ast.Node) {
	stmt, ok := n.(ast.Stmt)
	if !ok {
		return "", nil
	}
	left := 3
	for len(stack) > 0 {
		next := after(stack, stmt)
		if next == nil {
			// `if name != "" { _ = save() }` and then the text
			if len(stack) < 3 {
				return "", nil
			}
			branch, ok := stack[len(stack)-2].(*ast.IfStmt)
			if !ok {
				return "", nil
			}
			stack, stmt = stack[:len(stack)-2], branch
			continue
		}
		if left--; left < 0 {
			return "", nil
		}
		if text := b.success(next); text != "" {
			return text, next
		}
		switch next.(type) {
		case *ast.ReturnStmt, *ast.SelectStmt, *ast.ForStmt: // the latter two wait and see
			return "", nil
		}
		stmt = next
	}
	return "", nil
}

// success gives the text of a statement that says that all went well.
func (b *builder) success(stmt ast.Stmt) string {
	var said []ast.Expr
	switch stmt := stmt.(type) {
	case *ast.ExprStmt:
		call, ok := stmt.X.(*ast.CallExpr)
		if !ok || calleeName(call) == nil || !speaks.MatchString(calleeName(call).Name) || whisper.MatchString(calleeName(call).Name) {
			return ""
		}
		said = call.Args
	case *ast.ReturnStmt:
		said = stmt.Results
	}
	found := ""
	for _, x := range said {
		if call, ok := ast.Unparen(x).(*ast.CallExpr); ok && isError(b.Info.TypeOf(x)) && !speaks.MatchString(calleeName(call).String()) {
			continue // the text of an error
		}
		ast.Inspect(x, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.KeyValueExpr: // map[string]any{"success": true}
				value, isName := n.Value.(*ast.Ident)
				if key := strings.Trim(b.keyName(n.Key), `"`); isName && value.Name == "true" && (strings.EqualFold(key, "success") || strings.EqualFold(key, "ok")) {
					found = key + ": true"
				}
				return true
			case *ast.BasicLit:
				if n.Kind != token.STRING || found != "" {
					return true
				}
				if text, err := strconv.Unquote(n.Value); err == nil && worked.MatchString(text) && !butNot.MatchString(text) {
					found = strings.TrimSpace(text)
				}
			}
			return found == ""
		})
	}
	return found
}

func (b *builder) keyName(x ast.Expr) string {
	switch x := x.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.BasicLit:
		return x.Value
	}
	return ""
}
