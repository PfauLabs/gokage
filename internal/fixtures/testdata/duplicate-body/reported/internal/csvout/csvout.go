// Package csvout writes CSV.
package csvout

import (
	"strings"

	"example.com/export/internal/text"
)

// Render writes the rows.
func Render(rows [][]string) string {
	w := &Writer{limit: text.Width("a b")}
	for _, row := range rows {
		w.Line(row)
	}
	return w.out.String() + slug(clean(text.Lower("the end"))) + footer(rows) + trailer(rows)
}

// Writer collects lines.
type Writer struct {
	out   strings.Builder
	limit int
}

// Line adds a row.
func (w *Writer) Line(row []string) {
	for i, cell := range row {
		if i > 0 {
			w.out.WriteString(",")
		}
		if strings.ContainsAny(cell, ",\"\n") {
			cell = "\"" + strings.ReplaceAll(cell, "\"", "\"\"") + "\""
		}
		w.out.WriteString(cell)
	}
	w.out.WriteString("\n")
}

// slug does what text.Slug does. This package imports that one already.
func slug(title string) string {
	title = strings.ToLower(strings.TrimSpace(title))
	return strings.ReplaceAll(title, " ", "-")
}

// clean is called tidy in package clip. The two packages have nothing to do with each other, and
// a package for these three lines would cost more than it saves.
func clean(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

// footer and trailer do one thing under two names.
func footer(rows [][]string) string {
	cells := 0
	for _, row := range rows {
		cells += len(row)
	}
	return strings.Repeat("-", cells+len(rows))
}

func trailer(lines [][]string) string {
	n := 0
	for _, line := range lines {
		n += len(line)
	}
	return strings.Repeat("-", n+len(lines))
}
