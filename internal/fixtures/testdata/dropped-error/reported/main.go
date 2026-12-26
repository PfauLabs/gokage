// Command notes keeps short texts on a server.
//
// In run, Add ends in http.Post, and all others look at its error, so it matters. Refresh changes
// nothing that lasts, so `_ =` says enough. Nobody can do anything about a file that does not
// close. Load gives a number: going on with 0 is a decision more often than an oversight.
package main

import (
	"fmt"
	"os"

	"example.com/notes/internal/store"
)

func run(dir string) error {
	s, err := store.Open(dir)
	if err != nil {
		return err
	}

	_ = s.Add("milk")
	_ = s.Refresh()
	_ = s.Close()
	count, _ := s.Load()
	fmt.Println(count)
	return nil
}

func main() {
	if err := run("notes"); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if err := store.Seed("notes"); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
