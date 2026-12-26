// Package shelf keeps books in files.
package shelf

import (
	"errors"
	"os"
	"path/filepath"
)

// Shelf is a directory.
type Shelf struct{ dir string }

// Open gives a shelf.
func Open(dir string) *Shelf { return &Shelf{dir: dir} }

// Save writes a book.
func (s *Shelf) Save(name, text string) error {
	if name == "" {
		return errors.New("no name")
	}
	return os.WriteFile(filepath.Join(s.dir, name), []byte(text), 0o644)
}

// SaveHistory writes down who was here.
func (s *Shelf) SaveHistory(who string) error {
	return os.WriteFile(filepath.Join(s.dir, "history"), []byte(who), 0o644)
}

// Close writes a mark.
func (s *Shelf) Close() error { return os.WriteFile(filepath.Join(s.dir, "closed"), nil, 0o644) }

// Clear forgets the directory. It writes nothing.
func (s *Shelf) Clear() error {
	if s.dir == "" {
		return errors.New("no directory")
	}
	s.dir = ""
	return nil
}
