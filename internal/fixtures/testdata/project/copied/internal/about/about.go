package about

import "os"

// Run drops an error.
func Run() error {
	println(license())
	os.Rename("a", "b")
	return os.Remove("c")
}

func unused() {}
