// Package strings adds to the one of the standard library.
package strings

import "strings"

// TrimSpace is there so that others need to import one package only.
func TrimSpace(s string) string { return strings.TrimSpace(s) }
