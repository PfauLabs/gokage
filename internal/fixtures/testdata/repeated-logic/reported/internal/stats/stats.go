// Package stats prints numbers.
package stats

import "strconv"

// Size writes a number of bytes.
func Size(n int64) string {
	units := []string{"B", "KB", "MB", "GB"}
	unit := 0
	value := float64(n)
	for value >= 1000 && unit < len(units)-1 {
		value /= 1000
		unit++
	}
	if unit == 0 {
		return strconv.FormatInt(n, 10) + " " + units[0]
	}
	return trim(value) + " " + units[unit]
}

func trim(value float64) string {
	text := strconv.FormatFloat(value, 'f', 1, 64)
	if n := len(text); n > 2 && text[n-2:] == ".0" {
		return text[:n-2]
	}
	return text
}
