// Copied from https://github.com/someone/diff with small changes.

// Package diff names its source.
package diff

import "os"

// Run drops an error.
func Run() error {
	println("run")
	_ = os.Rename("a", "b")
	return os.Remove("c")
}

func unused() {}
