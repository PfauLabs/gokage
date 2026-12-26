// Package store counts the notes in a directory.
package store

import "os"

// Store is a directory with notes.
type Store struct {
	dir   string
	count int
}

// Open gives no store if there is no directory.
func Open(dir string) (*Store, error) {
	if _, err := os.Stat(dir); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

// Refresh counts the notes.
func (s *Store) Refresh() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	s.count = len(entries)
	return nil
}

// Load reads all notes.
func (s *Store) Load() (int, error) {
	if err := s.Refresh(); err != nil {
		return 0, err
	}
	return s.count, nil
}

// Close is there for io.Closer.
func (s *Store) Close() error {
	s.dir = ""
	return nil
}
