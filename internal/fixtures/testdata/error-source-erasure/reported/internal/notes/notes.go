// Package notes puts words around the errors of the store, some with %w and some without.
package notes

import (
	"errors"
	"fmt"
	"os"

	"example.com/notes/internal/store"
)

// Show returns a note.
func Show(name string) (string, error) {
	text, err := store.Get(name)
	if err != nil {
		return "", fmt.Errorf("show %s: %v", name, err)
	}
	return text, nil
}

// Lock keeps others away from a note.
func Lock(name string) error {
	if err := store.Hold(name); err != nil {
		return errors.New("lock: " + err.Error())
	}
	return nil
}

// Settings reads the settings.
func Settings() (string, error) {
	data, err := os.ReadFile("settings")
	if err != nil {
		return "", fmt.Errorf("settings: %s", err)
	}
	return string(data), nil
}

// Find wraps the error, so callers can ask for it.
func Find(name string) (string, error) {
	text, err := store.Get(name)
	if err != nil {
		return "", fmt.Errorf("find %s: %w", name, err)
	}
	return text, nil
}

// Rename loses the error too, and nobody asks for it.
func Rename(from, to string) error {
	if _, err := store.Get(from); err != nil {
		return fmt.Errorf("rename %s to %s: %v", from, to, err)
	}
	return nil
}
