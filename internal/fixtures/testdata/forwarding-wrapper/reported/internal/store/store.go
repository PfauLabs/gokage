// Package store keeps files.
package store

import (
	"path/filepath"

	"example.com/box/internal/names"
	"example.com/box/internal/strings"
)

// Store is a directory.
type Store struct {
	dir   string
	cache cache
}

type cache map[string]string

func (c cache) Get(name string) string { return c[name] }

// Open opens a directory.
func Open(dir string) *Store {
	if isHidden(dir) {
		return &Store{dir: dir}
	}
	return &Store{dir: dir, cache: cache{dir: dir}}
}

func isHidden(path string) bool { return names.IsHidden(path) }

// Get asks the cache, which its callers cannot reach.
func (s *Store) Get(name string) string { return s.cache.Get(name) }

// Size and size are two names on purpose, or one renaming away from one.
func (s *Store) Size() int { return s.size() }

func (s *Store) size() int { return len(strings.TrimSpace(s.dir)) }

// IsHidden is what others may call.
func IsHidden(path string) bool { return names.IsHidden(path) }

// Kind says what extension the path has.
func Kind(path string) string { return filepath.Ext(path) }
