// Package fuzzy lives below a license.
package fuzzy

import "os"

// Run drops an error.
func Run() error {
	println("run")
	_ = os.Rename("a", "b")
	return os.Remove("c")
}

func unused() {}
