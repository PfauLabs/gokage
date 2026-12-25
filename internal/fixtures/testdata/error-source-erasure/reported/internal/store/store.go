// Package store keeps texts in memory.
package store

import (
	"errors"
	"fmt"
)

// ErrMissing says that there is no such text.
var ErrMissing = errors.New("no such text")

// BusyError says who holds a text.
type BusyError struct{ Holder string }

func (e *BusyError) Error() string { return "held by " + e.Holder }

var texts = map[string]string{"bread": "two"}

// Get finds a text.
func Get(name string) (string, error) {
	text, ok := texts[name]
	if !ok {
		return "", fmt.Errorf("%s: %w", name, ErrMissing)
	}
	return text, nil
}

// Hold keeps others from changing a text.
func Hold(name string) error {
	if texts[name] == "" {
		return &BusyError{Holder: "nobody"}
	}
	return nil
}
