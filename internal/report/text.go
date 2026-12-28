package report

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/rule"
)

const (
	maxSnippet = 120
	tabWidth   = 4
)

const (
	bold       = "\x1b[1m"
	boldRed    = "\x1b[1;31m"
	boldYellow = "\x1b[1;33m"
	boldCyan   = "\x1b[1;36m"
	boldGreen  = "\x1b[1;32m"
	yellow     = "\x1b[33m"
	reset      = "\x1b[0m"
)

// painter puts text into a color, or leaves it alone when colors are off.
type painter bool

func (on painter) paint(color, text string) string {
	if !on || text == "" {
		return text
	}
	return color + text + reset
}

// Text writes the findings by file and line, each with its source line and carets under the
// code it is about; those without a location come last. Notes and a summary follow.
func Text(w io.Writer, r *diag.Report, color bool) error {
	p := painter(color)
	findings := slices.Clone(r.Findings)
	slices.SortFunc(findings, func(a, b *diag.Finding) int {
		if (a.At.File == "") != (b.At.File == "") {
			if a.At.File == "" {
				return 1
			}
			return -1
		}
		return cmp.Or(a.At.Compare(b.At),
			cmp.Compare(slices.Index(rule.All, a.Rule), slices.Index(rule.All, b.Rule)),
			cmp.Compare(a.Key, b.Key))
	})
	var out strings.Builder
	src := source{root: r.Root}
	for _, f := range findings {
		writeFinding(&out, f, &src, p)
	}
	for _, n := range r.Notes {
		fmt.Fprintf(&out, "%s: %s\n", p.paint(boldCyan, "note"), n.Message)
		if n.At.File != "" {
			fmt.Fprintf(&out, "  %s %s:%d:%d\n", p.paint(boldCyan, "-->"), n.At.File, n.At.Line, n.At.Column)
		}
	}
	if len(r.Notes) > 0 {
		out.WriteByte('\n')
	}
	out.WriteString(summary(r, p) + "\n")
	if hint := fixHint(r); hint != "" {
		out.WriteString(hint + "\n")
	}
	_, err := io.WriteString(w, out.String())
	return err
}

func writeFinding(out *strings.Builder, f *diag.Finding, src *source, p painter) {
	severity := f.Rule.Profile.Severity()
	color := boldYellow
	if severity == rule.Error {
		color = boldRed
	}
	fmt.Fprintf(out, "%s%s\n", p.paint(color, fmt.Sprintf("%s[%s]", severity, f.Rule.Name)), p.paint(bold, ": "+f.Message))

	number := strconv.Itoa(f.At.Line)
	gutter := strings.Repeat(" ", max(2, len(number)))
	if f.At.File != "" {
		fmt.Fprintf(out, "%s%s %s:%d:%d\n", gutter, p.paint(boldCyan, "-->"), f.At.File, f.At.Line, f.At.Column)
		if line, ok := src.line(f.At.File, f.At.Line); ok {
			text, offset, width := snippet(line, f.At)
			fmt.Fprintf(out, "%s %s\n", gutter, p.paint(boldCyan, "|"))
			fmt.Fprintf(out, "%s %s\n", p.paint(boldCyan, fmt.Sprintf("%*s |", len(gutter), number)), text)
			fmt.Fprintf(out, "%s %s %s%s\n", gutter, p.paint(boldCyan, "|"),
				strings.Repeat(" ", offset), p.paint(color, strings.Repeat("^", width)))
		}
	}
	for _, e := range f.Evidence {
		fmt.Fprintf(out, "%s %s %s\n", gutter, p.paint(boldCyan, "= evidence:"), e)
	}
	fmt.Fprintf(out, "%s %s %s %s\n", gutter, p.paint(boldCyan, "="), p.paint(boldGreen, "fix:"), f.Fix)
	fmt.Fprintf(out, "%s %s %s %s\n\n", gutter, p.paint(boldCyan, "="), p.paint(yellow, "legit if:"), legitIf(f))
}

// summary is "2 findings in 1 file (1 suppressed, 3 baselined)" or "gokage: no findings".
func summary(r *diag.Report, p painter) string {
	var hidden []string
	if r.Suppressed > 0 {
		hidden = append(hidden, fmt.Sprintf("%d suppressed", r.Suppressed))
	}
	if r.Baselined > 0 {
		hidden = append(hidden, fmt.Sprintf("%d baselined", r.Baselined))
	}
	if r.Preexisting > 0 {
		hidden = append(hidden, fmt.Sprintf("%d not new since %s", r.Preexisting, r.Since))
	}
	rest := ""
	if len(hidden) > 0 {
		rest = " (" + strings.Join(hidden, ", ") + ")"
	}
	if len(r.Findings) == 0 {
		return p.paint(bold, "gokage: no findings"+rest)
	}
	files := map[string]bool{}
	for _, f := range r.Findings {
		if f.At.File != "" {
			files[f.At.File] = true
		}
	}
	if len(files) > 0 {
		rest = " in " + diag.Counted(len(files), "file") + rest
	}
	return p.paint(boldRed, diag.Counted(len(r.Findings), "finding")) + p.paint(bold, rest)
}

// fixHint says how many findings `gokage fix` can take, if any.
func fixHint(r *diag.Report) string {
	fixable := 0
	for _, f := range r.Findings {
		if len(f.Edits) > 0 {
			fixable++
		}
	}
	if fixable == 0 {
		return ""
	}
	count := strconv.Itoa(fixable)
	if fixable == len(r.Findings) {
		count = "all"
	}
	return "gokage: `gokage fix` can fix " + count + " of them by itself"
}

// source reads lines of the reported files. It keeps one file, as findings come sorted by file.
type source struct {
	root, file string
	lines      []string
}

// line returns a line, counted from 1, without its line break. There is none when the file
// cannot be read or has changed since the analysis; the finding is then shown without it.
func (s *source) line(file string, number int) (string, bool) {
	if s.file != file {
		s.file, s.lines = file, nil
		if text, err := os.ReadFile(filepath.Join(s.root, filepath.FromSlash(file))); err == nil {
			s.lines = strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
		}
	}
	if number < 1 || number > len(s.lines) {
		return "", false
	}
	return strings.TrimSuffix(s.lines[number-1], "\r"), true
}

// snippet returns the line with tabs expanded, cut around the code when it is long, and where
// the carets go, in terminal cells. Code that ends on a later line is underlined to the end of
// this one.
func snippet(line string, at diag.Location) (text string, offset, width int) {
	endColumn := at.EndColumn
	if at.EndLine > at.Line {
		endColumn = len([]rune(strings.TrimRightFunc(line, unicode.IsSpace))) + 1
	}
	var runes []rune
	column, start, end := 1, -1, -1
	for _, c := range line {
		if column == at.Column {
			start = len(runes)
		}
		if column == endColumn {
			end = len(runes)
		}
		if c == '\t' {
			for range tabWidth - cells(runes)%tabWidth {
				runes = append(runes, ' ')
			}
		} else {
			runes = append(runes, c)
		}
		column++
	}
	if start < 0 {
		start = len(runes)
	}
	if end < 0 {
		end = len(runes)
	}

	first, last := 0, len(runes)
	before, after := "", ""
	if len(runes) > maxSnippet {
		room := maxSnippet
		if start > 30 {
			first, before = start-30, "…"
			room--
		}
		if last-first > room {
			last, after = first+room-1, "…"
		}
	}
	offset = len([]rune(before)) + cells(runes[first:start])
	if end = min(end, last); end > start {
		width = cells(runes[start:end])
	}
	return before + string(runes[first:last]) + after, offset, max(width, 1)
}

// wide holds the characters that take two cells in a terminal.
var wide = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x1100, Hi: 0x115f, Stride: 1}, // Hangul Jamo
		{Lo: 0x2e80, Hi: 0x303e, Stride: 1}, // CJK radicals and punctuation
		{Lo: 0x3041, Hi: 0xa4cf, Stride: 1}, // kana, CJK, Yi
		{Lo: 0xac00, Hi: 0xd7a3, Stride: 1}, // Hangul
		{Lo: 0xf900, Hi: 0xfaff, Stride: 1}, // CJK compatibility
		{Lo: 0xfe30, Hi: 0xfe6f, Stride: 1}, // CJK forms
		{Lo: 0xff00, Hi: 0xff60, Stride: 1}, // full width forms
		{Lo: 0xffe0, Hi: 0xffe6, Stride: 1},
	},
	R32: []unicode.Range32{
		{Lo: 0x1f300, Hi: 0x1f64f, Stride: 1}, // emoji
		{Lo: 0x1f900, Hi: 0x1f9ff, Stride: 1},
		{Lo: 0x20000, Hi: 0x3fffd, Stride: 1}, // CJK extensions
	},
}

// cells is how much room the characters take in a terminal.
func cells(runes []rune) int {
	n := 0
	for _, c := range runes {
		switch {
		case unicode.Is(wide, c):
			n += 2
		case !unicode.In(c, unicode.Mn, unicode.Me, unicode.Cf):
			n++
		}
	}
	return n
}
