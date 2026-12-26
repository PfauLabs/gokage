// Command shelf keeps books.
package main

import (
	"fmt"
	"log/slog"
	"os"

	"example.com/shelf/internal/shelf"
)

// add says that the book is saved, whatever has happened.
func add(s *shelf.Shelf, name string) {
	_ = s.Save(name, "a new book")
	fmt.Println("Book saved.")
}

// clearAll does so behind the branch with the write.
func clearAll(s *shelf.Shelf, name string) string {
	if name != "" {
		_ = s.Save(name, "")
	}
	return "All cleared."
}

// These are fine.

func checked(s *shelf.Shelf, name string) {
	if err := s.Save(name, ""); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Book saved.")
}

func explained(s *shelf.Shelf, name string) {
	_ = s.Save(name, "") // the next run saves it again
	fmt.Println("Book saved.")
}

// The text does not say that it has worked.
func modest(s *shelf.Shelf, name string) {
	_ = s.Save(name, "")
	fmt.Println("The book could not be saved for sure.")
}

// Nobody relies on what is only there to look for mistakes.
func quiet(s *shelf.Shelf, name string) {
	_ = s.Save(name, "")
	slog.Debug("book saved")
}

// The text is not about the history, and closing is no work of its own.
func about(s *shelf.Shelf) {
	_ = s.SaveHistory("me")
	fmt.Println("Book saved.")
	_ = s.Close()
	fmt.Println("Done.")
}

// Nothing lasts here.
func forget(s *shelf.Shelf) {
	_ = s.Clear()
	fmt.Println("All cleared.")
}

func main() {
	s := shelf.Open(os.Args[1])
	add(s, "a")
	fmt.Println(clearAll(s, "a"))
	checked(s, "a")
	explained(s, "a")
	modest(s, "a")
	quiet(s, "a")
	about(s)
	forget(s)
}
