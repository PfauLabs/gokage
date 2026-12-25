package about

import "os"

// Run drops an error.
func Run() error {
	println(license())
	_ = os.Rename("a", "b")
	return os.Remove("c")
}

func unused() {}
