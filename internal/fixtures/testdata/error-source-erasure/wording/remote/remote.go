// Package remote talks to a server.
package remote

import (
	"errors"
	"fmt"
	"os"
)

// ErrGone and ErrBusy are answers of the server.
var (
	ErrGone = errors.New("gone")
	ErrBusy = errors.New("busy")
)

// SlowError says how long it took.
type SlowError struct{ Seconds int }

func (e *SlowError) Error() string { return fmt.Sprintf("slow: %d", e.Seconds) }

func ask(name string) error {
	switch len(name) {
	case 0:
		return ErrGone
	case 1:
		return ErrBusy
	}
	return nil
}

// Get makes a new error of the text alone.
func Get(name string) error {
	if err := ask(name); err != nil {
		return errors.New(err.Error())
	}
	return nil
}

// List loses two errors in one place.
func List(name string) error {
	if err := ask(name); err != nil {
		return fmt.Errorf("list %s: %s", name, err)
	}
	return nil
}

// Put loses a type.
func Put(name string) error {
	if len(name) > 3 {
		return fmt.Errorf("put: %q", &SlowError{len(name)})
	}
	return nil
}

// Ping makes the text in two steps.
func Ping(name string) error {
	if _, err := os.Stat(name); err != nil {
		return errors.New(fmt.Sprintf("ping %s: %v", name, err))
	}
	return nil
}
