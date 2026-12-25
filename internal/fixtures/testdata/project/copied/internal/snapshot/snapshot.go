// Package snapshot has a table that is derived from the input/output statistics, with names
// taken from /etc/passwd. Neither is a project.
package snapshot

import "os"

// Run drops an error.
func Run() error {
	println("run")
	_ = os.Rename("a", "b")
	return os.Remove("c")
}

func unused() {}
