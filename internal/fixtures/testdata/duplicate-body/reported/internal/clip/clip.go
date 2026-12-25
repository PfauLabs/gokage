// Package clip writes rows for the clipboard.
package clip

import str "strings"

// Render writes the rows.
func Render(rows [][]string) string {
	var w Writer
	for _, row := range rows {
		w.Line(row)
	}
	return w.out.String() + tidy(lower("the end")) + header(rows)
}

// Writer collects lines.
type Writer struct{ out str.Builder }

// Line looks like the method in csvout, but it writes to the builder of another type. The
// fields differ, so the bodies are not the same.
func (w *Writer) Line(row []string) {
	for i, cell := range row {
		if i > 0 {
			w.out.WriteString(",")
		}
		if str.ContainsAny(cell, ",\"\n") {
			cell = "\"" + str.ReplaceAll(cell, "\"", "\"\"") + "\""
		}
		w.out.WriteString(cell)
	}
	w.out.WriteString("\n")
}

func tidy(cell string) string {
	cell = str.ReplaceAll(cell, "\r\n", "\n")
	cell = str.ReplaceAll(cell, "\n", " ")
	return str.TrimSpace(cell)
}

func lower(s string) string { return str.ToLower(str.TrimSpace(str.TrimPrefix(s, "the "))) }

// header differs from footer in one string, and what it does is something else.
func header(rows [][]string) string {
	cells := 0
	for _, row := range rows {
		cells += len(row)
	}
	return str.Repeat("=", cells+len(rows))
}
