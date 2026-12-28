// Package store keeps ships. Use [Open], and then [Store.Ship] or [Store.FindShip].
package store

// Store is made by [Open]. Its file is written by Store.flushAll and read by Store.readAll.
type Store struct {
	name string
	// maxRetries is how often readAll tries.
	retries int
}

// Open reads a file, as [os.Open] does.
func Open(name string) *Store {
	s := &Store{name: name, retries: 3}
	s.readAll()
	return s
}

func (s *Store) readAll() { s.retries-- }

// Ship finds a ship.
func (s *Store) Ship(name string) string { return s.name + name }

// Retries tells how many are left.
func (s *Store) Retries() int { return s.retries }
