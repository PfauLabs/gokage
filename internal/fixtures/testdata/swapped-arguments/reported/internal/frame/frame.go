// Package frame knows pictures and what is around them.
package frame

import "os"

// Picture is something to look at.
type Picture struct {
	Width, Height int
	Title         string
}

// Turn puts the picture on its side.
func (p *Picture) Turn() {
	p.resize(p.Height, p.Width)
	wall, corner := "left", "top"
	p.hang(p.Title, wall)
	p.hang(p.Title, corner)
	p.hang(corner, wall)
	note := "on its side"
	p.annotate(note, p.Title)
	a, b := p.Width, p.Height
	if larger(b, a) {
		p.resize(a, b)
	}
	size1, size2 := 1, 2
	p.scale(size2, size1)
}

// Lend carries the picture to a shop and back to its room.
func (p *Picture) Lend(room, shop string) {
	p.carry(room, shop)
	p.carry(shop, room)
}

func (p *Picture) carry(room, shop string) { println(p.Title, room, shop) }

func (p *Picture) resize(width, height int) { p.Width, p.Height = width, height }

func (p *Picture) hang(wall, title string) { println(wall, title) }

func (p *Picture) annotate(title string, note any) { println(title, note) }

func larger(a, b int) bool { return a > b }

func (p *Picture) scale(size1, size2 int) { p.Width = p.Width * size1 / size2 }

// Save writes the title, and takes the old file back if that fails.
func (p *Picture) Save(path string) error {
	oldPath, newPath := path, path+".new"
	if err := os.Rename(oldPath, newPath); err != nil {
		return err
	}
	if err := os.WriteFile(oldPath, []byte(p.Title), 0o600); err != nil {
		return os.Rename(newPath, oldPath)
	}
	return nil
}
