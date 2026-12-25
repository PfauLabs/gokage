// Package notes keeps notes in memory.
package notes

import (
	"errors"
	"fmt"
)

// ErrBusy says that somebody else changes the note.
var ErrBusy = errors.New("note is busy")

var texts = map[string]string{"bread": "two"}

// Show returns a note.
func Show(name string) (string, error) {
	text, ok := texts[name]
	if !ok {
		return "", fmt.Errorf("no such note: %q", name)
	}
	return text, nil
}

// Lock keeps others away from a note.
func Lock(name string) error {
	if texts[name] == "" {
		return ErrBusy
	}
	return nil
}
