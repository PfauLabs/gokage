package rules

import (
	"cmp"
	"fmt"
	"go/version"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// stdlibReimplementation reports helpers whose whole body is a way to write a function of the
// standard library, and lists of keys that longer functions collect and sort. Copies of a
// helper are left to duplicate-body, so that no place gets two findings.
func stdlibReimplementation(c *context) []*diag.Finding {
	settled := map[program.ID]bool{}
	for _, class := range c.duplicates() {
		for _, id := range class {
			settled[id] = true
		}
	}
	var out []*diag.Finding
	for _, s := range c.Symbols {
		if s.Body == nil || settled[s.ID] || !s.Handwritten() || s.File.Constrained || !c.live()[s.ID] { // unwired-code reports dead ones
			continue
		}
		t, ok := c.twinOf(s)
		if !ok {
			continue
		}
		settled[s.ID] = true // a list of keys in it is the same finding
		if f := c.reimplements(s, t); f != nil {
			out = append(out, f)
		}
	}
	return append(out, c.keyLists(settled)...)
}

// libraryTwin is a function of the library that does what some code does.
type libraryTwin struct {
	*models.Helper
	// call has the arguments as the code names them.
	call string
	// args are the arguments as facts.Text has them.
	args []string
}

// name is the function that the call names first.
func (t *libraryTwin) name() string {
	name, _, _ := strings.Cut(strings.TrimPrefix(t.Call, "!"), "(")
	return name
}

func (t *libraryTwin) builtin() bool { return !strings.Contains(t.name(), ".") }

// knownTo tells whether the doc comment of a helper names the function: whoever wrote it knows
// the library.
func (t *libraryTwin) knownTo(s *program.Symbol) bool {
	return !t.builtin() && strings.Contains(s.Body.Doc, t.name())
}

func (c *context) reimplements(s *program.Symbol, t libraryTwin) *diag.Finding {
	if t.knownTo(s) {
		return nil
	}
	replaceable := c.replaceable(s, t)
	if !replaceable && (t.Slight || strings.HasPrefix(s.Body.Text.Code, "return ")) {
		return nil // one line for another
	}
	f := &diag.Finding{
		Key: s.Name, At: c.At(s.ID),
		Message:  fmt.Sprintf("`%s` does what `%s` does", c.Display(s.ID), t.call),
		Evidence: []string{t.since(s.File.Go)},
		Fix:      fmt.Sprintf("delete `%s` and use `%s` instead", c.Display(s.ID), t.call),
		LegitIf:  "the helper has to stay, for example because it is about to do more",
	}
	if !replaceable {
		f.Fix = "write `" + t.statement() + "` as its body"
		f.LegitIf = "the body has to stay, for example because it is about to do more"
	}
	if t.Note != "" {
		f.Fix += "; " + t.Note
	}
	return f
}

func (t *libraryTwin) since(file string) string {
	return fmt.Sprintf("the code is written for %s, and `%s` exists since %s", goName(file), t.name(), goName(t.Go))
}

// statement is the body that a helper needs with the library.
func (t *libraryTwin) statement() string {
	if t.Gives == "" {
		return t.call
	}
	return "return " + t.call
}

func goName(v string) string { return "Go " + strings.TrimPrefix(v, "go") }

// replaceable tells whether callers can write the call themselves. A helper that knows
// something its callers do not, or that has a story, keeps its name.
func (c *context) replaceable(s *program.Symbol, t libraryTwin) bool {
	return s.Decl.Kind == facts.Func && !c.IsPublic(s) && !strings.Contains(strings.TrimSpace(s.Body.Doc), "\n") &&
		t.takesParams() &&
		// min and max are no values.
		!(t.builtin() && slices.ContainsFunc(s.In, func(i int32) bool { return c.Refs[i].Access != facts.Call }))
}

// takesParams tells whether the call needs nothing but the parameters of the helper.
func (t *libraryTwin) takesParams() bool {
	return !slices.ContainsFunc(t.args, func(arg string) bool { return !isParam(arg) })
}

func isParam(arg string) bool {
	return len(arg) > 1 && arg[0] == 'p' && strings.Trim(arg[1:], "0123456789") == ""
}

// twinOf finds the function of the library that a helper repeats.
func (c *context) twinOf(s *program.Symbol) (libraryTwin, bool) {
	return c.findTwin(&s.Body.Text, s.File.Go)
}

func (c *context) findTwin(text *facts.Text, goVersion string) (libraryTwin, bool) {
	if text.Code == "" {
		return libraryTwin{}, false
	}
	for i := range c.models.Stdlib.Helpers {
		h := &c.models.Stdlib.Helpers[i]
		if version.Compare(goVersion, h.Go) < 0 {
			continue
		}
		var found []libraryTwin
		for _, code := range h.Code {
			if t, ok := c.matchHelper(h, code, text); ok {
				found = append(found, t)
			}
		}
		if len(found) > 0 {
			// min(a, b) reads better than min(b, a).
			return slices.MinFunc(found, func(x, y libraryTwin) int { return cmp.Compare(strings.Join(x.args, " "), strings.Join(y.args, " ")) }), true
		}
	}
	return libraryTwin{}, false
}

// matchHelper compares code and types with those of the model.
func (c *context) matchHelper(h *models.Helper, code string, text *facts.Text) (libraryTwin, bool) {
	m := matcher{bound: map[string]string{}, operands: text.Values}
	if !m.match(code, text.Code) {
		return libraryTwin{}, false
	}
	t := libraryTwin{Helper: h, call: h.Call}
	first := m.operand(m.bound[firstArg(code)])
	for i, want := range h.Takes {
		arg := fmt.Sprintf("p%d", i)
		o := m.operand(m.bound[arg])
		if o == nil || !m.match(want, o.Type) {
			return t, false
		}
		// The call reads all arguments, and the code maybe only the first.
		if slices.ContainsFunc(o.Through, func(p string) bool { return !slices.Contains(first.Through, p) }) {
			return t, false
		}
		t.args = append(t.args, o.Text)
	}
	if text.Gives != "" && !m.match(h.Gives, text.Gives) || h.Exact != "" && !slices.Contains(c.models.Stdlib.Exact, m.bound[h.Exact]) {
		return t, false
	}
	t.call = m.fill(h.Call)
	return t, true
}

// matcher compares texts with patterns. In a pattern p0, p1 and so on stand for an operand of
// the code, and a capital letter alone for any type or number, the same each time.
type matcher struct {
	bound    map[string]string
	operands []facts.Operand
}

// operand finds the operand with a text, or nil.
func (m *matcher) operand(text string) *facts.Operand {
	i := slices.IndexFunc(m.operands, func(o facts.Operand) bool { return o.Text == text })
	if i < 0 {
		return nil
	}
	return &m.operands[i]
}

// firstArg is the parameter that a pattern names first.
func firstArg(code string) string {
	for i := range len(code) {
		if argument(code, i) {
			return code[i : i+2]
		}
	}
	return ""
}

func (m *matcher) match(pattern, text string) bool {
	for i := 0; i < len(pattern); i++ {
		isArg := argument(pattern, i)
		if !isArg && !placeholder(pattern, i) {
			if text == "" || text[0] != pattern[i] {
				return false
			}
			text = text[1:]
			continue
		}
		name := pattern[i : i+1]
		if isArg {
			name = pattern[i : i+2]
			i++
		}
		part := text[:balanced(text, pattern[i+1:])]
		known, isKnown := m.bound[name]
		if isKnown && known != part {
			return false
		}
		m.bound[name] = part
		if isArg && !isKnown {
			// What a loop goes over is computed once by the code and by the call, so it may do
			// some work.
			if o := m.operand(part); o == nil || o.Works && !strings.HasSuffix(pattern[:i-1], "range ") {
				return false
			}
		}
		text = text[len(part):]
	}
	return text == ""
}

// fill writes a call with the operands as they stand in the source.
func (m *matcher) fill(call string) string {
	var w strings.Builder
	for i := 0; i < len(call); i++ {
		if !argument(call, i) {
			w.WriteByte(call[i])
			continue
		}
		code := m.operand(m.bound[call[i:i+2]]).Code
		i++
		if list, ok := strings.CutSuffix(code, "}"); ok && strings.HasPrefix(code, "[]") && strings.HasPrefix(call[i+1:], "...") {
			_, list, _ = strings.Cut(list, "{")
			code = strings.Trim(list, ", ") // []T{a, b}... is a, b
			i += len("...")
		}
		w.WriteString(code)
	}
	return w.String()
}

func argument(s string, i int) bool {
	return s[i] == 'p' && (i == 0 || !inName(s[i-1])) && i+1 < len(s) && '0' <= s[i+1] && s[i+1] <= '9'
}

func placeholder(s string, i int) bool {
	return 'A' <= s[i] && s[i] <= 'Z' && (i == 0 || !inName(s[i-1])) && (i+1 == len(s) || !inName(s[i+1]))
}

func inName(c byte) bool {
	return c == '_' || c == '.' || c == '"' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// balanced finds where a part of a text ends: at a closing bracket, or outside of brackets and
// quotes where the text goes on as the rest of the pattern does.
func balanced(text, rest string) int {
	stop := rest[:min(len(rest), 1)]
	if strings.HasPrefix(rest, "...") {
		stop = "..."
	}
	depth := 0
	quote := byte(0)
	for i := 0; i < len(text); i++ {
		switch b := text[i]; {
		case quote != 0:
			if b == '\\' && quote != '`' {
				i++
			} else if b == quote {
				quote = 0
			}
		case depth == 0 && stop != "" && strings.HasPrefix(text[i:], stop):
			return i
		case b == '"' || b == '\'' || b == '`':
			quote = b
		case b == '(' || b == '[' || b == '{':
			depth++
		case b == ')' || b == ']' || b == '}':
			if depth--; depth < 0 {
				return i
			}
		}
	}
	return len(text)
}

// keyLists reports the keys of a map that a longer function collects and sorts.
func (c *context) keyLists(settled map[program.ID]bool) []*diag.Finding {
	var out []*diag.Finding
	for _, pkg := range c.Sorted() {
		times := map[string]int{}
		for i := range pkg.KeyLists {
			l := &pkg.KeyLists[i]
			file := &pkg.Files[l.Pos.File]
			if id := pkg.ID(l.Func); !maintained(pkg, l.Pos.File) || file.Constrained || id != program.None && (settled[id] || !c.live()[id]) {
				continue
			}
			t, ok := c.findTwin(&l.Text, file.Go)
			if !ok {
				continue
			}
			key := holder(pkg, l.Func) + " " + l.Name
			times[key]++
			f := &diag.Finding{
				Key: fmt.Sprintf("%s %d", key, times[key]), At: program.Place(pkg, l.Pos),
				Message:  fmt.Sprintf("`%s` fills `%s` by hand with what `%s` gives", c.Short(holder(pkg, l.Func)), l.Name, t.call),
				Evidence: []string{t.since(file.Go)},
				Fix:      fmt.Sprintf("write `%s := %s` instead of the loop and the sort", l.Name, t.call),
				LegitIf:  "the loop is about to do more",
			}
			if t.Note != "" {
				f.Fix += "; " + t.Note
			}
			out = append(out, f)
		}
	}
	return out
}
