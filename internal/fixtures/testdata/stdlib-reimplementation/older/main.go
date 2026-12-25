// Command older has to build with Go 1.20, which has strings.CutPrefix and no package slices.
package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	name, ok := cutPrefix(os.Args[0], "./")
	fmt.Println(name, ok, contains(os.Args, "-v"))
}

func cutPrefix(s, prefix string) (string, bool) {
	if !strings.HasPrefix(s, prefix) {
		return s, false
	}
	return s[len(prefix):], true
}

func contains(list []string, word string) bool {
	for _, w := range list {
		if w == word {
			return true
		}
	}
	return false
}
