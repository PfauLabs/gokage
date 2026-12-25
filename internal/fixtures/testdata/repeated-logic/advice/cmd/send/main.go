// Command send sends things.
package main

import (
	"fmt"
	"os"
	"strings"

	"example.com/advice/internal/pier"
	"example.com/advice/internal/port"
	"example.com/advice/internal/ship"
)

func main() {
	args := os.Args[1:]
	fmt.Println(ship.Title(args[0]), ship.Count(args[0]), ship.Weigh(args[0]), ship.Walk(args[0]), ship.Climb(args[0]))
	fmt.Println(ship.Read(args[0]))
	fmt.Println(ship.Load(args[0]))
	fmt.Println(ship.Save(args[0], args[1]), ship.Keep(args[0], args[1]))
	var dock ship.Dock
	fmt.Println(dock.Lock(args[0]), dock.Hold(args[1]), pier.Near(1, 2))
	run := func(query string) ([]string, error) { return []string{query}, nil }
	fmt.Println(port.List(run, 3))
	fmt.Println(pier.List(run, 4))
	fmt.Println(options(args))
}

func options(args []string) map[string]string {
	out := map[string]string{}
	for i, arg := range args {
		name, ok := strings.CutPrefix(arg, "--")
		if !ok || strings.TrimSpace(name) == "" {
			fmt.Println("what to send", i, strings.ToUpper(arg))
			continue
		}
		key, value, _ := strings.Cut(name, "=")
		out[strings.ToLower(key)] = strings.TrimSpace(value)
	}
	return out
}
