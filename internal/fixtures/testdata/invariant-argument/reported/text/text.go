// Package text could be for others, too.
package text

// Cut cuts.
func Cut(s string, hard bool) string {
	if hard {
		return s[:1]
	}
	return s
}
