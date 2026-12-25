// Command notes keeps notes in files.
package main

import (
	"log"

	"example.com/notes/internal/notes"
)

// main logs what comes back. Read and Parse have logged it already, List has not.
func main() {
	if err := run(); err != nil {
		log.Fatalf("notes: %v", err)
	}
	if err := notes.Quiet(); err != nil {
		panic(err)
	}
}

func run() error {
	text, err := notes.Read("milk")
	if err != nil {
		return err
	}
	if err := notes.List(text); err != nil {
		log.Println("list:", err)
	}
	return nil
}
