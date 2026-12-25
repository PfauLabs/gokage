// Command box keeps files.
package main

import (
	"log"
	"os"

	"example.com/box/internal/paths"
	"example.com/box/internal/store"
)

func main() {
	dir, err := cleanPath(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	s := store.Open(dir)
	log.Print(s.Get("a"), s.Size(), store.IsHidden(dir), trim(dir), isAbsolute(dir), store.Kind(dir), readAll(dir))
}

// cleanPath checks a path that the user gives.
func cleanPath(path string) (string, error) { return paths.Clean(path) }

func isAbsolute(path string) bool { return paths.HasRoot(path) }

func trim(path string) string { return paths.Trim(path, "/") }

// readAll delegates to paths.
func readAll(path string) string { return paths.ReadAll(path) }
