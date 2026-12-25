// Command probe is excluded for one rule only.
package main

import "os"

func main() { println(probe() == nil) }

func probe() error {
	_ = os.Truncate("probe", 0)
	return os.Remove("probe/old")
}

func unusedHere() {}
