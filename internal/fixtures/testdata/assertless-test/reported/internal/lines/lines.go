// Package lines works on the lines of a log.
package lines

import "strings"

// Strip leaves out the date.
func Strip(line string) string {
	if _, rest, ok := strings.Cut(line, " "); ok {
		return rest
	}
	return line
}

// Count tells how many lines there are.
func Count(text string) int { return strings.Count(text, "\n") + 1 }
