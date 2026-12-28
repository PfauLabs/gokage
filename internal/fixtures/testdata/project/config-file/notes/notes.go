// Package notes writes numbers down.
package notes

import (
	"os"
	"strconv"
)

// Note is harmless according to `[models.errors]`.
func Note(n int) error { return os.WriteFile("note", []byte(strconv.Itoa(n)), 0o600) }

// Count is an ordinary function.
func Count(n int) error { return os.WriteFile("count", []byte(strconv.Itoa(n+1)), 0o600) }
