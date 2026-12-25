// Package audit is not under `[api] public`, so its exported names need a user.
package audit

import "errors"

var errOdd = errors.New("odd")

// Entry is a line of the log.
type Entry struct{ Size int }

// Note is harmless according to `[models.errors]`.
func Note(n int) (*Entry, error) {
	if n%2 == 1 {
		return nil, errOdd
	}
	return &Entry{n}, nil
}

// Count is an ordinary function.
func Count(n int) (*Entry, error) {
	if n%2 == 1 {
		return nil, errOdd
	}
	return &Entry{n + 1}, nil
}

// Record matters, because the configuration says so.
func Record(n int) error {
	if n%2 == 1 {
		return errOdd
	}
	return nil
}

// Unused is reported.
func Unused() {}
