package shop

import (
	"io"
	"strings"
)

// Bill prints a table with a helper of this package.
func Bill(w io.Writer, rows [][]string) int {
	rows = append([][]string{{"item", "price"}}, rows...)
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
		printRow(w, row, widths)
		if n == 0 {
			printRow(w, []string{strings.Repeat("-", widths[0]+len(row))}, widths)
		}
	}
	return len(rows)
}

func printRow(w io.Writer, cells []string, widths []int) {
	for i, cell := range cells {
		io.WriteString(w, cell+strings.Repeat(" ", widths[i]-len(cell)))
	}
}
