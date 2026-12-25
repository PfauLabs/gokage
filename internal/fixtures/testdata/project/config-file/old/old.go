// Package old is excluded: no findings, but what it uses is used.
package old

import "os"

// Run drops an error.
func Run() error {
	_ = os.Mkdir("run", 0o700)
	return os.Remove("lock")
}

// Unused stays silent.
func Unused() {}
