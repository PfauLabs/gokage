// Package shelf could be for others, too.
package shelf

import "log"

// Shelf holds things.
type Shelf interface {
	Put(thing string)
	Dust(times int)
}

// Wall is a shelf on the wall.
type Wall struct{}

// Put puts.
func (Wall) Put(thing string) { log.Print("up goes ", thing) }

// Dust dusts.
func (Wall) Dust(times int) { log.Print("dust ", times) }

// Floor is a shelf on the floor.
type Floor struct{}

// Put puts.
func (Floor) Put(thing string) { log.Print("down goes ", thing) }

// Dust dusts.
func (Floor) Dust(times int) { log.Print("sweep ", times) }

// Fill fills shelves.
func Fill(shelves ...Shelf) {
	for _, s := range shelves {
		s.Put("a book")
	}
}
