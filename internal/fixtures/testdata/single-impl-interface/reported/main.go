// Command thumbs makes small pictures.
package main

import (
	"fmt"
	"os"
	"strings"

	"example.com/thumbs/internal/resize"
	"example.com/thumbs/internal/store"
)

// putter is fine: it keeps main apart from package store, which has the only type behind it.
type putter interface {
	Put(name string, width int) error
}

func run(p putter, s store.Storage, o resize.Opener, by resize.Scaler, log logger) error {
	name, err := o.Open("in.png")
	if err != nil {
		return err
	}
	log.Print(name)
	if s.Has(name) {
		return nil
	}
	return p.Put(name, by.Scale(640)+resize.Twice(by, 640))
}

// logger is implemented by the type below and by the recorder of the test.
type logger interface{ Print(text string) }

type stderr struct{}

func (stderr) Print(text string) { fmt.Fprintln(os.Stderr, text) }

// source is fine: a *strings.Reader comes from the standard library.
type source interface{ Len() int }

type words []string

func (w words) Len() int { return len(w) }

func size(s source) int { return s.Len() }

func main() {
	disk := store.NewDisk("out")
	if err := run(disk, disk, resize.Files(), resize.Half{}, stderr{}); err != nil {
		stderr{}.Print(err.Error())
	}
	fmt.Println(store.Later(&store.Quartz{}, 5))
	fmt.Println(size(words{"a"}), size(strings.NewReader("abc")))
	fmt.Println(resize.Sum(resize.Side(2), resize.Side(3)), resize.Describe(resize.Half{}))
}
