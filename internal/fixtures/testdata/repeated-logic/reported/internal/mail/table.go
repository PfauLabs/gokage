package mail

import (
	"io"
	"strings"
)

// Index prints a table with a copy of that helper.
func Index(w io.Writer, rows [][]string) int {
	io.WriteString(w, "mail\n")
	widths := make([]int, 8)
	for _, row := range rows {
		for i, cell := range row {
			if i < len(widths) && len(cell) > widths[i] {
				widths[i] = len(cell)
			}
		}
	}
	for n, row := range rows {
		if len(row) == 0 {
			continue
		}
		writeCells(w, row, widths)
		if n == 0 {
			writeCells(w, []string{strings.Repeat("-", widths[0]+len(row))}, widths)
		}
	}
	return len(widths)
}

func writeCells(w io.Writer, cells []string, widths []int) {
	for i, cell := range cells {
		io.WriteString(w, cell+strings.Repeat(" ", widths[i]-len(cell)))
	}
}
