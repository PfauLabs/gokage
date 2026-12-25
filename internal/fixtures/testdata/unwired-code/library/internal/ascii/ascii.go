// Package ascii is internal: other modules cannot import it, whatever it exports.
package ascii

import "strings"

// Fold is used by the public package.
func Fold(s string) string { return strings.ToLower(s) }

// IsASCII is exported and unused.
func IsASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return true
}
