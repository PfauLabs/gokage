package store

// Seed and seedTwo look at each error of the store.
func Seed(dir string) error {
	s, err := Open(dir)
	if err != nil {
		return err
	}
	if err := s.Add("first"); err != nil {
		return err
	}
	if err := s.Refresh(); err != nil {
		return err
	}
	return seedTwo(s)
}

func seedTwo(s *Store) error {
	if err := s.Add("second"); err != nil {
		return err
	}
	if err := s.Close(); err != nil {
		return err
	}
	other := &Store{dir: s.dir}
	return other.shut()
}

func (s *Store) shut() error { return s.Close() }
