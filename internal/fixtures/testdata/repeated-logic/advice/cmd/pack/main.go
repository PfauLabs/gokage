// Command pack packs things.
package main

import (
	"fmt"
	"os"
	"strings"

	"example.com/advice/internal/box"
)

func main() {
	args := os.Args[1:]
	fmt.Println(box.Shorten(args[0], 7), box.Label(args[0]), box.Stamp(args[0]))
	fmt.Println(options(args))
}

func options(args []string) map[string]string {
	out := map[string]string{}
	for i, arg := range args {
		name, ok := strings.CutPrefix(arg, "--")
		if !ok || strings.TrimSpace(name) == "" {
			fmt.Println("what to pack", i, strings.ToUpper(arg))
			continue
		}
		key, value, _ := strings.Cut(name, "=")
		out[strings.ToLower(key)] = strings.TrimSpace(value)
	}
	return out
}
