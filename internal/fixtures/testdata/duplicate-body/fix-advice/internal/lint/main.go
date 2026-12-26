// Command lint is the other one.
package main

import (
	"fmt"
	"os"
	"strings"

	"example.com/build/internal/cache"
)

func main() { fmt.Println(cache.Name(arg("path"))) }

func arg(name string) string {
	for _, a := range os.Args[1:] {
		if value, ok := strings.CutPrefix(a, name+"="); ok {
			return value
		}
	}
	if name == "all" {
		return "every"
	}
	return ""
}
