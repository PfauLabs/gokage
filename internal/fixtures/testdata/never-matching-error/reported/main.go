// Command notes shows the notes of a user.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"example.com/notes/internal/notes"
	"example.com/notes/internal/store"
)

// main asks for four errors. notes.Show and notes.Lock have turned theirs into text, and so has
// notes.Settings, whose error comes from the standard library. Those of notes.Find arrive.
func main() {
	text, err := notes.Show("milk")
	if errors.Is(err, store.ErrMissing) {
		text = "nothing yet"
	}
	fmt.Println(text)

	switch err := notes.Lock("milk").(type) {
	case *store.BusyError:
		fmt.Println("held by", err.Holder)
	case nil:
		fmt.Println("yours")
	}

	if _, err := notes.Open("a"); os.IsNotExist(err) {
		os.Exit(2)
	}
	if _, err := notes.Peek("a"); os.IsNotExist(err) {
		os.Exit(3)
	}
	if err, ok := notes.Take("a").(*store.BusyError); ok {
		fmt.Println(err.Holder)
	}
	if _, err := notes.Find("milk"); err == store.ErrMissing {
		os.Exit(4)
	}
	settings, err := notes.Settings()
	if errors.Is(err, fs.ErrNotExist) {
		settings = "none"
	}
	fmt.Println(settings)
	fmt.Println(store.Explain(store.Put("a")), store.Lost(store.Put("b")))

	if _, err := notes.Find("milk"); errors.Is(err, store.ErrMissing) {
		fmt.Println("not found")
	}
	if err := notes.Rename("milk", "bread"); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
