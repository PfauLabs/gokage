// Package deep keeps a copy of what the user has typed. That is no other project.
package deep

import "os"

// Run drops an error.
func Run() error {
	println("run")
	_ = os.Rename("a", "b")
	return os.Remove("c")
}

func unused() {}
