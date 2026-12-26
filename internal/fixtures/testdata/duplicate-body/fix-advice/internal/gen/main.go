// Command gen lives below internal/, like the other one. Both import package cache already, so
// the advice names that one.
package main

import (
	"fmt"
	"os"
	"strings"

	"example.com/build/internal/cache"
)

func main() { fmt.Println(binary(cache.Name(arg("name"))), cache.All("a")) }

func binary(s string) string {
	s = strings.Trim(strings.ReplaceAll(s, ":", "_"), ". ")
	if s == "" {
		s = "unnamed"
	}
	if s == "all" {
		return "every"
	}
	return s + ".bin"
}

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
